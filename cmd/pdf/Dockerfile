# The Dockerfile builds the go application for pdf parsing. Please note:
# - The runtime image is set to linux/amd64 as the Data Extraction Module is only available for this architecture.
# - The Go build is done using cross-compilation to target linux/amd64 (using qemu emulation fails if we want to use it for building).
# - Includes debugging support with Delve for development (can be disabled with --build-arg ENABLE_DEBUG=false)

# Build argument to control whether debugging tools should be installed
ARG ENABLE_DEBUG=true


# Stage 0: Fetch All dependencies (Libreoffice and Apryse) in a separate stage to leverage caching
# This stage uses linux/amd64 platform as the Apryse Data Extraction Module is only available for this architecture
# Additionally, this optionally builds Delve debugger for development use
FROM --platform=linux/amd64 golang:1.24-trixie AS dependencies

# Pass the build argument to this stage
ARG ENABLE_DEBUG=false

WORKDIR /apryse

# Download the Apryse (PDFTron) Go SDK from GitHub and its SHA256 checksum, in order to have the shared libraries
ARG APPYSE_NATIVE_LIB_URL="https://github.com/ApryseSDK/pdftron-go/archive/v2.4.10.tar.gz"
ARG APPYSE_NATIVE_LIB_SHA256="sha256:5b7bbda3bc3061c6c23985d9a9cab4c9e65460d8d5c89f07a289ec511aacb007"

# Where to download the Apryse Data Extraction Module from and its SHA256 checksum
ARG APRYSE_DATA_EXTRACTION_URL="https://docs.apryse.com/downloads/DataExtractionModuleLinux.tar.gz"
ARG APRYSE_DATA_EXTRACTION_SHA256="sha256:6ce59f51cf84ac755f4f2602540ace1b76af64d08fcdf7fb7c10b4636c9a4876"

# Where to download the Apryse OCR Module from and its SHA256 checksum
ARG APRYSE_OCR_URL="https://www.pdftron.com/downloads/OCRModuleLinux.tar.gz"
ARG APRYSE_OCR_SHA256="sha256:f3b63447c12f1c1876c88c41bddf6765f88642d7f47b4912c4be015c04c16667"

# LibreOffice download parameters
ARG LIBREOFFICE_DOWNLOAD_URL="https://download.documentfoundation.org/libreoffice/stable/25.8.1/rpm/x86_64/LibreOffice_25.8.1_Linux_x86-64_rpm.tar.gz"
ARG LIBREOFFICE_DOWNLOAD_SHA256="sha256:4870fda60c99a145a5ce1d7dfab9fbbef3dbe68dcdf9ae1ad5fcde68deb02a9e"

RUN mkdir -p /apryse/Lib

# Use ADD so the remote file participates in build cache; --checksum enforces integrity.
ADD --checksum=${LIBREOFFICE_DOWNLOAD_SHA256} ${LIBREOFFICE_DOWNLOAD_URL} /tmp/libreoffice.tar.gz
ADD --checksum=${APPYSE_NATIVE_LIB_SHA256} ${APPYSE_NATIVE_LIB_URL} /tmp/pdftron-go.tar.gz
ADD --checksum=${APRYSE_DATA_EXTRACTION_SHA256} ${APRYSE_DATA_EXTRACTION_URL} /tmp/apryse_data_extraction.tar.gz
ADD --checksum=${APRYSE_OCR_SHA256} ${APRYSE_OCR_URL} /tmp/apryse_ocr.tar.gz
RUN mkdir -p /tmp/apryse_ocr/ && tar -xzf /tmp/apryse_ocr.tar.gz -C /tmp/apryse_ocr && rm /tmp/apryse_ocr.tar.gz
RUN cp -r /tmp/apryse_ocr/Lib/* /apryse/Lib && rm -rf /tmp/apryse_ocr
RUN mkdir -p /tmp/apryse_data_extraction/ && tar -xzf /tmp/apryse_data_extraction.tar.gz -C /tmp/apryse_data_extraction
RUN cp -r /tmp/apryse_data_extraction/Lib/Linux /apryse/Lib && rm -rf /tmp/apryse_data_extraction
# Extract the Apryse (PDFTron) Go SDK and copy the shared libraries to the same location
RUN mkdir -p /tmp/apryse/ && tar -xzf /tmp/pdftron-go.tar.gz --strip-components 1 -C /tmp/apryse
RUN rm /tmp/pdftron-go.tar.gz && cp -r /tmp/apryse/shared_libs/unix_x86_64/Lib/* /apryse/Lib
# Install Delve debugger for development use (specifically for linux/amd64) - conditional
RUN if [ "$ENABLE_DEBUG" = "true" ]; then go install github.com/go-delve/delve/cmd/dlv@latest; fi

# Stage 1: Build stage using golang image with cross-compilation tools
FROM golang:1.24-trixie AS builder

WORKDIR /build

# Install wget, tar, cross-compilation tools, and debugging tools
RUN apt-get update && apt-get install -y \
    wget \
    tar \
    gcc-x86-64-linux-gnu \
    g++-x86-64-linux-gnu \
    libc6-dev-amd64-cross \
    libstdc++-12-dev-amd64-cross

# Copy go mod and sum files
COPY go.mod go.sum ./

# Download dependencies (this will download PDFTron shared libraries)
RUN --mount=type=cache,target=/go/pkg/mod go mod download
# Copy the entire source code
COPY . .

# Set up cross-compilation environment for linux/amd64
ENV GOOS=linux
ENV GOARCH=amd64
ENV CGO_ENABLED=1
ENV CC=x86_64-linux-gnu-gcc
ENV CXX=x86_64-linux-gnu-g++

# Build the application using Go cross-compilation for linux/amd64 (dynamic linking)
# Include debug symbols for development use
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go build -gcflags="all=-N -l" -tags lambda.norpc -o /build/pdf-processor ./cmd/pdf

# Stage 2: Final runtime image using AWS Lambda base image (linux/amd64)
FROM --platform=linux/amd64 public.ecr.aws/lambda/provided:al2023 AS runtime

# Install dependencies for pdftron and LibreOffice
RUN dnf install -y \
    libatomic \
    fontconfig \
    xorg-x11-fonts-* \
    libSM.x86_64 \
    libXinerama-devel \
    google-noto-sans-cjk-fonts \
    binutils \
    tar \
    gzip \
    xz \
    openssl \
    nss-tools \
    dbus-libs \
    cups-libs \
    libxslt \
    && dnf clean all

RUN cp /lib64/libssl.so.3 /lib64/libssl3.so

# Copy LibreOffice from the dependencies stage to leverage caching
COPY --from=dependencies /tmp/libreoffice.tar.gz /tmp/libreoffice.tar.gz

# Install LibreOffice
RUN set -eux \
    && libre_tmp="$(mktemp -d -t libreoffice-XXXXXXXX)" \
    && tar -xzf /tmp/libreoffice.tar.gz -C "${libre_tmp}" --strip-components 1 \
    && rpm -Uvh "${libre_tmp}/RPMS/"*.rpm \
    && rm -rf "${libre_tmp}" /tmp/libreoffice.tar.gz \
    && ln -s /usr/bin/libreoffice25.8 /usr/bin/libreoffice

# Copy the built Go binary with debug symbols
COPY --from=builder /build/pdf-processor ${LAMBDA_TASK_ROOT}/
COPY --from=builder /build/config/* ${LAMBDA_TASK_ROOT}/config/

# Copy Delve debugger for development use
COPY --from=dependencies /go/bin/dlv* ${LAMBDA_TASK_ROOT}/
# Copy the Apryse native libraries and the Data Extraction Module
COPY --from=dependencies /apryse/Lib/ ${LAMBDA_TASK_ROOT}/apryse/Lib/

# Set library path for shared libraries
ENV LD_LIBRARY_PATH="${LAMBDA_TASK_ROOT}/apryse/Lib:/lib64:/usr/lib64:${LD_LIBRARY_PATH}"
ENV AWS_LAMBDA_FUNCTION_TIMEOUT=9000
# Per https://docs.apryse.com/core/faq/error-env-locale-configuration, set locale to C
ENV LC_ALL=C
# Create storage directory for IQNECT
RUN mkdir ${LAMBDA_TASK_ROOT}/iqnect_storage

# Make sure the binary is executable
RUN chmod +x ${LAMBDA_TASK_ROOT}/pdf-processor

ENTRYPOINT [ "/var/task/pdf-processor" ]
