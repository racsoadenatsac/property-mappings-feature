package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"

	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"iqnect.ai/api/internal/adapter"
	"iqnect.ai/api/internal/adapter/cbadapter"
	"iqnect.ai/api/internal/app"
	"iqnect.ai/api/internal/dispatch"
	"iqnect.ai/api/internal/queue"
	awsqueue "iqnect.ai/api/internal/queue/aws"
	"iqnect.ai/api/internal/storage"

	"log/slog"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/config"
	"iqnect.ai/api/internal/crypto"
)

var awsFlag bool
var localFlag bool

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	// Set up the processIndexQueue goroutine, that will process the queue every 5 seconds
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)
	var application *app.Application

	var rootCmd = &cobra.Command{
		Use: "iqnect-cli",
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Validate the flags to ensure only one is set
			if awsFlag && localFlag {
				return errors.New("only one of --aws or --local must be set")
			}
			if !awsFlag && !localFlag {
				return errors.New("one of --aws or --local must be set")
			}
			if awsFlag {
				logger.Info("Initializing a CLI that connects to AWS resources")
				application = getAwsApplication(ctx, logger)
			} else if localFlag {
				logger.Info("Initializing a CLI that connects to local resources")
				application = getLocalApplication(ctx, logger)
			}
			// Ensure that the application is shutdown when the main function exits
			return nil
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			application.Shutdown()
		},
	}
	// Add global flags available to all commands
	rootCmd.PersistentFlags().BoolVar(&awsFlag, "aws", false, "Run in AWS mode")
	rootCmd.PersistentFlags().BoolVar(&localFlag, "local", false, "Run in local mode")

	// encrypt-value command
	var encryptValueCmd = &cobra.Command{
		Use:   "encrypt-value",
		Short: "Encrypts a value",
		Run: func(cmd *cobra.Command, args []string) {
			value, _ := cmd.Flags().GetString("value")
			if value == "" {
				log.Fatal("Please provide a value to encrypt using --value")
			}

			encryptedValue, err := application.Services.Encryptor.Encrypt(ctx, value)
			if err != nil {
				log.Fatalf("Error encrypting value %v", err)
			}
			fmt.Printf("Encrypted value: %s\n", encryptedValue)
		},
	}
	encryptValueCmd.Flags().String("value", "", "The value to be encrypted")

	// generates-saml-certs command
	var generateSamlCertsCmd = &cobra.Command{
		Use:   "generates-saml-certs",
		Short: "Generates a 2048-bit PKCS#8 private key and a self-signed certificate in PEM format",
		Run: func(cmd *cobra.Command, args []string) {
			key, cert, err := application.Services.Tenant.GenerateSamlCerts()
			if err != nil {
				log.Fatalf("Error generating SAML certs: %v", err)
			}

			encryptedKey, err := application.Services.Encryptor.Encrypt(ctx, string(key)) // Encryption of the key

			if err != nil {
				log.Fatalf("Error encrypting %v", err)
			}

			// Output each component directly
			fmt.Println("Private Key (Decrypted):")
			fmt.Println(string(key))

			fmt.Println("\nPrivate Key (Encrypted):")
			fmt.Println(encryptedKey)

			fmt.Println("\nCertificate:")
			fmt.Println(string(cert))
		},
	}

	// import-cb-system command
	var importCbProjectCmd = &cobra.Command{
		Use:   "import-cb-system",
		Short: "Imports a Codebeamer system data",
		Run: func(cmd *cobra.Command, args []string) {
			systemIDStr, _ := cmd.Flags().GetString("system-id")
			if systemIDStr == "" {
				log.Fatal("Please provide a system ID to import using --system-id")
			}

			systemID, err := uuid.Parse(systemIDStr)
			if err != nil {
				log.Fatalf("Error parsing system ID: %v", err)
			}

			projects, _ := cmd.Flags().GetStringArray("project")
			if len(projects) == 0 {
				log.Fatal("Please provide at least one project using --project")
			}

			// Parse the projects and trackers
			var projectSpecs []adapter.ProjectSpec
			for _, projectStr := range projects {
				// Split by ':'
				parts := strings.Split(projectStr, ":")
				projectID := parts[0]
				var trackerIDs []string
				if len(parts) > 1 {
					trackerIDs = strings.Split(parts[1], ",")
				}
				projectSpec := adapter.ProjectSpec{
					ProjectID:  projectID,
					TrackerIDs: trackerIDs,
				}
				projectSpecs = append(projectSpecs, projectSpec)
			}

			importCbSystem(ctx, application, systemID, projectSpecs)
		},
	}

	// Define the --system-id and --project flags
	importCbProjectCmd.Flags().String("system-id", "", "The system ID to import")
	importCbProjectCmd.Flags().StringArray("project", []string{}, "Projects to import in the format projectID[:trackerID1,trackerID2,...]")

	// New command to list registered systems
	var listSystemsCmd = &cobra.Command{
		Use:   "list-systems",
		Short: "Lists the registered systems in the application",
		Run: func(cmd *cobra.Command, args []string) {
			listSystems(ctx, application)
		},
	}

	// Add the commands to the root command
	rootCmd.AddCommand(encryptValueCmd)
	rootCmd.AddCommand(generateSamlCertsCmd)
	rootCmd.AddCommand(importCbProjectCmd)
	rootCmd.AddCommand(listSystemsCmd)

	// Execute the root command
	if err := rootCmd.Execute(); err != nil {
		log.Fatal(err)
	}
}

func getAwsApplication(ctx context.Context, logger *slog.Logger) *app.Application {
	// Load the AWS configuration. Remember to set the AWS_PROFILE environment variable
	awsConfig, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		logger.Error("unable to get aws sdk config/creds", "error", err.Error())
		os.Exit(1)
	}

	kmsClient := kms.NewFromConfig(awsConfig)
	smClient := secretsmanager.NewFromConfig(awsConfig)
	if smClient == nil {
		logger.Error("unable to get secrets manager client")
		os.Exit(1)
	}

	appConfig, err := config.NewConfigFromSecretsManager(ctx, smClient, "/Backend")
	if err != nil {
		logger.Error("unable to get config", "error", err.Error())
		os.Exit(1)
	}
	// Need to replace the RDS endpoint with the local one
	// Regular expression to match the host:port part
	re := regexp.MustCompile(`(@)([^/]+)(:\d+)/`)
	newHostPort := "@localhost:9998/"
	// Replace the RDS endpoint with the local one
	appConfig.Database.ConnString = re.ReplaceAllString(appConfig.Database.ConnString, newHostPort)

	encryptor := crypto.NewAWSEncryptor(kmsClient, *appConfig.AWS.EncryptionKeyAlias)
	jwt, err := crypto.NewAWSJWTService(ctx, kmsClient, *appConfig.AWS.JWTKeyAlias)
	if err != nil {
		logger.Error("failed to create aws jwt service", "error", err.Error())
		os.Exit(1)
	}

	sqsClient := sqs.NewFromConfig(awsConfig)
	lambdaClient := lambda.NewFromConfig(awsConfig)
	indexQueue := awsqueue.NewSQSQueue[*dto.IndexResourceRequest](sqsClient, appConfig.AWS.SQS.IndexQueueURL)
	aiTaskDispatcher := dispatch.NewLambdaAsyncDispatcher[*dto.AITaskQueueItem](lambdaClient, "AITaskProcessor")
	documentTaskDispatcher := dispatch.NewLambdaAsyncDispatcher[*dto.DocumentTaskQueueItem](lambdaClient, "PDFProcessor")

	storageClient := storage.NewS3Storage(*appConfig.AWS.S3StorageBucket, *appConfig.AWS.S3StorageCloudFront, awsConfig)

	// Create the application and initialize it
	application, err := app.NewApplication(appConfig, logger, encryptor, jwt, indexQueue, aiTaskDispatcher, documentTaskDispatcher, storageClient, app.Options{WithQdrant: true})
	if err != nil {
		logger.Error("unable to create application", "error", err)
		os.Exit(1)
	}
	return application
}

func getLocalApplication(ctx context.Context, logger *slog.Logger) *app.Application {
	appConfig, err := config.NewConfigFromFile(ctx, "config/config.json")
	if err != nil {
		logger.Error("unable to get config", "error", err.Error())
		os.Exit(1)
	}
	logger.Info("loaded application config", "config", appConfig)

	// will generate a key if not found
	jwtKey, err := crypto.GetKeyFromFile("config/jwt.key")
	if err != nil {
		log.Fatalf("couldn't get jwt key %s", err.Error())
	}

	ssoKey, err := crypto.GetKeyFromFile("config/sso.key")
	if err != nil {
		log.Fatalf("couldn't get sso key: %s", err.Error())
	}

	encryptor := crypto.NewAESEncryptor(ssoKey)
	jwtService := crypto.NewLocalJWTService(jwtKey)

	var application *app.Application
	indexQueue := queue.NewLocalQueue[*dto.IndexResourceRequest]()
	aiTaskDispatcher := dispatch.NewLocalDispatcher(func(item *dto.AITaskQueueItem) error {
		return application.Services.AI.ProcessAITaskHandler(ctx, item)
	})
	documentTaskDispatcher := dispatch.NewRuntimeInterfaceEmulatorDispatcher[*dto.DocumentTaskQueueItem](*appConfig.Local.DocumentTaskQueueBaseURL)

	// Create the application and initialize it
	application, err = app.NewApplication(appConfig, logger, encryptor, jwtService, indexQueue, aiTaskDispatcher, documentTaskDispatcher, storage.NewLocalStorage(*appConfig.Domain), app.Options{WithQdrant: true})

	if err != nil {
		logger.Error("unable to create application", "error", err)
		os.Exit(1)
	}

	return application
}

func importCbSystem(ctx context.Context, app *app.Application, systemID uuid.UUID, projectSpecs []adapter.ProjectSpec) {
	logger := internal.GetLoggerFromContext(ctx, "function", "importCbSystem")

	cbPoller := cbadapter.New(logger, app.Services.Encryptor, app.Services.AI, app.EntitiesRepository)

	system, err := app.EntitiesRepository.GetSystem(ctx, systemID)
	if err != nil {
		log.Fatalf("Could not find a system with id '%s'", systemID)
	}

	err = cbPoller.IndexProjects(system, projectSpecs...)
	if err != nil {
		log.Fatalf("Error indexing projects: %v", err)
	}
}

func listSystems(ctx context.Context, app *app.Application) {
	// Create an empty query for retrieving all systems
	query := *model.NewQuery(model.NewGroupFilter("AND", []model.QueryFilter{}), []model.SortOption{}, 0, 0)

	// Retrieve all systems
	systems, err := app.EntitiesRepository.GetAllSystems(ctx, query)
	if err != nil {
		log.Fatalf("No systems could be retrieved")
	}

	// Retrieve all OAuth clients
	oauthClients, err := app.EntitiesRepository.GetAllOAuthClients(ctx)
	if err != nil {
		log.Fatalf("No OAuth clients could be retrieved")
	}

	// Create a map to easily lookup OAuth clients by their SystemID
	oauthClientMap := make(map[uuid.UUID]*model.OAuth2Client)
	for _, client := range oauthClients {
		if client.SystemID != nil {
			oauthClientMap[*client.SystemID] = &client
		}
	}

	// Create a new table writer using go-pretty
	t := table.NewWriter()
	t.SetStyle(table.StyleBold)
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"ID", "TenantID", "Software", "SoftwareVersion", "AllowedOrigins", "CreatedOn", "OAuth Client ID", "OAuth Client Secret"})

	// Set column configurations for better readability
	t.SetColumnConfigs([]table.ColumnConfig{
		{Number: 1, Align: text.AlignLeft},
		{Number: 2, Align: text.AlignLeft},
		{Number: 3, Align: text.AlignLeft},
		{Number: 4, Align: text.AlignLeft},
		{Number: 5, Align: text.AlignLeft},
		{Number: 6, Align: text.AlignLeft},
		{Number: 7, Align: text.AlignLeft},
		{Number: 8, Align: text.AlignLeft},
	})

	// Append each system's details along with the associated OAuth client
	for _, system := range systems {
		client := oauthClientMap[system.ID]
		if client != nil {
			t.AppendRow(table.Row{
				system.ID,
				system.TenantID,
				system.Software,
				system.SoftwareVersion,
				system.AllowedOrigins,
				system.CreatedOn,
				client.ID,
				client.Secret,
			})
		} else {
			t.AppendRow(table.Row{
				system.ID,
				system.TenantID,
				system.Software,
				system.SoftwareVersion,
				system.AllowedOrigins,
				system.CreatedOn,
				"N/A", // No OAuth client found for this system
				"N/A",
			})
		}
	}

	// Render the table
	t.Render()
}
