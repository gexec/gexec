package common

import (
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/upload"
)

// SetupUploads opens the upload backend of the configuration.
func SetupUploads(cfg *config.Config) (upload.Upload, error) {
	switch cfg.Upload.Driver {
	case "file":
		return upload.NewFileUpload(cfg.Upload)
	case "s3":
		return upload.NewS3Upload(cfg.Upload)
	case "minio":
		return upload.NewS3Upload(cfg.Upload)
	}

	return nil, upload.ErrUnknownDriver
}
