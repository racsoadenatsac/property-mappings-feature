package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdacontext"
	"github.com/spf13/cobra"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"iqnect.ai/api/internal/app"
	"iqnect.ai/api/internal/dispatch"
	"iqnect.ai/api/internal/queue"
	"iqnect.ai/api/internal/storage"

	"log/slog"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/config"
	"iqnect.ai/api/internal/crypto"
)

const EnvIsLambda = "_HANDLER"
const EnvLambdaFunctionName = "AWS_LAMBDA_FUNCTION_NAME"
const EnvLambdaForceLocal = "LAMBDA_FORCE_LOCAL"

func main() {

	ctx := context.Background()

	var isLambda bool
	var logger *slog.Logger
	var application *app.Application

	if _, isLambda = os.LookupEnv(EnvIsLambda); isLambda {
		lambdaFunctionName := os.Getenv(EnvLambdaFunctionName)
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
		slog.SetDefault(logger)

		logger.Info("Running pdf processor in Lambda mode", "function", lambdaFunctionName)
		// Add a logger that is used during initialization
		ctx = context.WithValue(ctx, internal.ContextKeyLogger, logger)
		if forceLocal, exists := os.LookupEnv(EnvLambdaForceLocal); exists && forceLocal == "true" {
			logger.Info("Forcing local application mode")
			application = getLocalApplication(ctx, logger)
		} else {
			application = getAwsApplication(ctx, logger)
		}
		// Create a closure that captures the application instance
		handler := func(ctx context.Context, payload dto.DocumentTaskQueueItem) error {
			return processDocumentTask(ctx, payload, application)
		}
		// Now just handle the lambda function to start the processing
		lambda.StartWithOptions(handler, lambda.WithEnableSIGTERM(application.Shutdown))
	} else {
		logger = slog.New(slog.NewTextHandler(os.Stdout, nil))
		logger.Info("Running pdf processor in CLI mode")
		slog.SetDefault(logger)
		// Add a logger that is used during initialization
		ctx = context.WithValue(ctx, internal.ContextKeyLogger, logger)
		application = getLocalApplication(ctx, logger)
		runCLI(ctx, logger, application)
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

	encryptor := crypto.NewAWSEncryptor(kmsClient, *appConfig.AWS.EncryptionKeyAlias)
	jwt, err := crypto.NewAWSJWTService(ctx, kmsClient, *appConfig.AWS.JWTKeyAlias)
	if err != nil {
		logger.Error("failed to create aws jwt service", "error", err.Error())
		os.Exit(1)
	}

	indexQueue := queue.NewLocalQueue[*dto.IndexResourceRequest]()
	aiTaskDispatcher := dispatch.NewLocalDispatcher(func(*dto.AITaskQueueItem) error { return nil })
	documentTaskDispatcher := dispatch.NewLocalDispatcher(func(*dto.DocumentTaskQueueItem) error { return nil })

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

	indexQueue := queue.NewLocalQueue[*dto.IndexResourceRequest]()
	aiTaskDispatcher := dispatch.NewLocalDispatcher(func(*dto.AITaskQueueItem) error { return nil })
	documentTaskDispatcher := dispatch.NewLocalDispatcher(func(*dto.DocumentTaskQueueItem) error { return nil })

	// Create the application and initialize it
	application, err := app.NewApplication(appConfig, logger, encryptor, jwtService, indexQueue, aiTaskDispatcher, documentTaskDispatcher, storage.NewLocalStorage(*appConfig.Domain), app.Options{WithQdrant: true})

	if err != nil {
		logger.Error("unable to create application", "error", err)
		os.Exit(1)
	}

	return application
}

func processDocumentTask(ctx context.Context, payload dto.DocumentTaskQueueItem, app *app.Application) error {
	lc, _ := lambdacontext.FromContext(ctx)
	logger := app.Logger.With("lambda_invocation_id", lc.AwsRequestID, "task_id", payload.ID)
	ctx = context.WithValue(ctx, internal.ContextKeyLogger, logger)
	ctx = context.WithValue(ctx, internal.ContextKeyPrincipal, dto.IQNECTSystemUser)

	task, err := app.EntitiesRepository.GetDocumentTask(ctx, payload.ID)
	if err != nil {
		logger.Error("error fetching document task", "task_id", payload.ID, "error", err)
		return err
	}
	task.Status = model.DocumentTaskStatusInProgress
	if task.StartedOn == nil {
		now := time.Now().UTC()
		task.StartedOn = &now
	}

	fileBytes, err := app.Clients.Storage.FetchFromStorage(task.StorageKey)
	if err != nil {
		failTask(ctx, app, task, logger, "error fetching file from storage", err)
		return err
	}

	path, cleanup, err := writeTempPDF(fileBytes, task.FileName)
	if err != nil {
		failTask(ctx, app, task, logger, "error creating temp file", err)
		cleanup()
		return err
	}

	if err := app.EntitiesRepository.UpdateDocumentTask(ctx, task); err != nil {
		logger.Error("error updating document task", "task_id", payload.ID, "error", err)
		cleanup()
		return err
	}

	logger.Info("processing task", "task", task)
	taskArgs := &TaskArguments{}
	if len(task.Arguments) > 0 {
		var args TaskArguments
		if err := json.Unmarshal(task.Arguments, &args); err != nil {
			logger.Warn("failed to parse task arguments, using defaults", "error", err)
		} else {
			taskArgs = &args
		}
	} else {
		logger.Info("no task arguments provided, using defaults")
	}

	out, err := processPDF(ctx, app, task.FileType, path, taskArgs)
	if err != nil {
		failTask(ctx, app, task, logger, "error processing PDF", err)
		cleanup()
		return err
	}
	task.Status = model.DocumentTaskStatusCompleted

	if out.FileReference != nil {
		fileBytes, err := os.ReadFile(*out.FileReference)
		if err != nil {
			logger.Error("error reading updated file for task", "task_id", payload.ID, "file_reference", *out.FileReference, "error", err)
			failTask(ctx, app, task, logger, "error reading file reference", err)
			cleanup()
			return err
		}
		storageKey, err := app.Clients.Storage.UploadFile(task.TenantID.String(), fileBytes, fmt.Sprintf("task_%s_processed.pdf", task.ID.String()))
		if err != nil {
			logger.Error("error uploading updated file to storage", "task_id", payload.ID, "file_reference", *out.FileReference, "error", err)
			failTask(ctx, app, task, logger, "error uploading file reference to storage", err)
			cleanup()
			return err
		}
		out.FileReference = &storageKey
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		logger.Error("error encoding document task response", "task_id", payload.ID, "error", err)
		failTask(ctx, app, task, logger, "error encoding document task response", err)
		cleanup()
		return err
	}

	outKey, err := app.Clients.Storage.UploadFile(task.TenantID.String(), buf.Bytes(), fmt.Sprintf("document_task_%s_response.json", task.ID.String()))
	if err != nil {
		logger.Error("error uploading document task response to storage", "task_id", payload.ID, "error", err)
		failTask(ctx, app, task, logger, "error uploading document task response to storage", err)
		cleanup()
		return err
	}
	task.Response = json.RawMessage(fmt.Sprintf(`{"storage_key":"%s"}`, outKey))
	if err := app.EntitiesRepository.UpdateDocumentTask(ctx, task); err != nil {
		logger.Error("error updating document task", "task_id", payload.ID, "error", err)
		cleanup()
		return err
	}
	logger.Info("completed processing file", "task_id", payload.ID)
	cleanup()
	return nil
}

func runCLI(ctx context.Context, logger *slog.Logger, application *app.Application) {
	var rootCmd = &cobra.Command{
		Use: "iqnect-pdf-processor",
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			application.Shutdown()
		},
	}

	var processPdfCommand = &cobra.Command{
		Use:   "process-pdf [file-path]",
		Short: "Gets a path to a file on the same file system and processes it using apryse",
		Run: func(cmd *cobra.Command, args []string) {
			pdfFilePath, _ := cmd.Flags().GetString("file-path")

			// Check if the file exists, and if not, exit
			if _, err := os.Stat(pdfFilePath); os.IsNotExist(err) {
				logger.Error("file does not exist", "file_path", pdfFilePath)
				os.Exit(1)
			}

			out, err := processPDF(ctx, application, "application/pdf", pdfFilePath, &TaskArguments{})
			// print the output or error
			if err != nil {
				logger.Error("error processing pdf", "error", err)
				os.Exit(1)
			} else {
				fmt.Println(out)
			}
		},
	}

	// Define the process-pdf command flags
	processPdfCommand.Flags().String("file-path", "", "The path to the PDF file to process")
	rootCmd.AddCommand(processPdfCommand)

	// Execute the root command
	if err := rootCmd.Execute(); err != nil {
		log.Fatal(err)
	}
}

func catch(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("%v", r)
	}
}

func failTask(ctx context.Context, app *app.Application, task *model.DocumentTask, logger *slog.Logger, msg string, err error) {
	task.Status = model.DocumentTaskStatusFailed
	task.Errors = fmt.Sprintf("%s: %v", msg, err)
	if uerr := app.EntitiesRepository.UpdateDocumentTask(ctx, task); uerr != nil {
		logger.Error("error updating document task", "task_id", task.ID, "error", uerr)
	}
	logger.Error(msg, "task_id", task.ID, "error", err)
}
