package log

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type logger struct {
	logger *zap.Logger
}

type LoggerMetaData struct {
	LogLevel    string
	Service     string
	AppVersion  string
	LogFilePath string
}

type LogField struct {
	Key   string
	Value any
}

var (
	globalLogger logger
	once         sync.Once
)

func InitLogger(metaData LoggerMetaData) {
	once.Do(func() {
		zapConfig := zap.NewProductionConfig()
		zapConfig.EncoderConfig.EncodeDuration = zapcore.MillisDurationEncoder
		zapConfig.EncoderConfig.EncodeTime = zapcore.RFC3339TimeEncoder
		if metaData.LogFilePath != "" {
			if err := os.MkdirAll(filepath.Dir(metaData.LogFilePath), 0o755); err != nil {
				panic(fmt.Errorf("failed to create log directory: %w", err))
			}
			zapConfig.OutputPaths = append(zapConfig.OutputPaths, metaData.LogFilePath)
		}

		zapOptions := []zap.Option{
			zap.AddCaller(),
			zap.AddCallerSkip(1),
			zap.Fields(
				zap.String("service", metaData.Service),
				zap.String("app_version", metaData.AppVersion),
			),
		}

		stackTraceLevel := zap.ErrorLevel
		if metaData.LogLevel != "" {
			logLevel, err := zapcore.ParseLevel(metaData.LogLevel)
			if err != nil {
				panic(fmt.Errorf("failed parse log level, err detail: %v", err))
			}

			stackTraceLevel = logLevel
			zapOptions = append(zapOptions, zap.IncreaseLevel(logLevel))
		}

		zapOptions = append(zapOptions, zap.AddStacktrace(stackTraceLevel))

		globalLogger.logger = zap.Must(zapConfig.Build(zapOptions...))
	})
}

func GetLogger() logger {
	if globalLogger.logger == nil {
		return logger{
			logger: zap.NewNop(),
		}
	}

	return globalLogger
}

func Info(ctx context.Context, msg string, fields ...LogField) {
	// TODO: add fields
	GetLogger().logger.Info(msg)
}

func Error(ctx context.Context, msg string, err error, fields ...LogField) {
	// TODO: add fields
	GetLogger().logger.Error(msg, zap.Error(err))
}

// ErrorFromCaller logs an error from a wrapper while attributing it to that
// wrapper's caller.
func ErrorFromCaller(ctx context.Context, msg string, err error) {
	GetLogger().logger.WithOptions(zap.AddCallerSkip(1)).Error(msg, zap.Error(err))
}

func Fatal(ctx context.Context, msg string, err error, fields ...LogField) {
	// TODO: add fields
	GetLogger().logger.Fatal(msg, zap.Error(err))
}
