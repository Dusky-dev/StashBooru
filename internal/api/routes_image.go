package api

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os/exec"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/stashapp/stash/internal/manager"
	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/internal/static"
	"github.com/stashapp/stash/pkg/file"
	"github.com/stashapp/stash/pkg/fsutil"
	"github.com/stashapp/stash/pkg/image"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/utils"
)

type ImageFinder interface {
	models.ImageGetter
	FindByChecksum(ctx context.Context, checksum string) ([]*models.Image, error)
}

type imageRoutes struct {
	routes
	imageFinder ImageFinder
	fileGetter  models.FileGetter
}

func (rs imageRoutes) Routes() chi.Router {
	if config, err := loadMediaUpscalingConfig(); err != nil {
		logger.Warnf("could not load media upscaling configuration: %v", err)
	} else {
		applyMediaUpscalingConfig(config)
	}
	resolveUpscalingDefault()

	r := chi.NewRouter()
	r.Get("/thumbnail-compression", rs.ThumbnailCompressionStatus)
	r.Post("/thumbnail-compression", rs.ThumbnailCompressionApply)
	r.Get("/storage-estimate", rs.StorageEstimateStatus)
	r.Post("/storage-estimate", rs.StorageEstimateStart)
	r.Get("/storage-backup-preflight", rs.StorageBackupPreflightStatus)
	r.Post("/storage-backup-preflight", rs.StorageBackupPreflightStart)
	r.Get("/storage-candidate", rs.StorageCandidateStatus)
	r.Post("/storage-candidate", rs.StorageCandidateStart)
	r.Get("/storage-recovery", rs.StorageRecoveryStatus)
	r.Post("/storage-recovery", rs.StorageRecoveryStart)
	r.Get("/storage-missing-original-rehearsal", rs.MissingOriginalRehearsalStatus)
	r.Post("/storage-missing-original-rehearsal", rs.MissingOriginalRehearsalStart)
	r.Post("/storage-missing-original-audit", rs.MissingOriginalScratchAudit)
	r.Get("/storage-restore-plan", rs.StorageRestorePlanStatus)
	r.Post("/storage-restore-plan", rs.StorageRestorePlanStart)
	r.Get("/storage-shadow", rs.StorageShadowImage)
	r.Get("/storage-shadow-members", rs.StorageShadowMembers)
	r.Get("/storage-shadow-selection", rs.StorageShadowSelectionStatus)
	r.Post("/storage-shadow-selection", rs.StorageShadowSelectionAction)
	r.Post("/storage-shadow-preflight", rs.StorageShadowPreflight)
	r.Get("/storage-shadow-thumbnail", rs.StorageShadowThumbnail)
	r.Get("/storage-shadow-download", rs.StorageShadowDownload)
	r.Head("/storage-shadow-download", rs.StorageShadowDownload)
	r.Get("/storage-consumer-audit", rs.StorageConsumerAuditStatus)
	r.Post("/storage-consumer-audit", rs.StorageConsumerAuditStart)
	r.Get("/media-backup", rs.MediaBackupStatus)
	r.Post("/media-backup", rs.MediaBackupAction)
	r.Get("/trash", handleTrashGet)
	r.Post("/trash", handleTrashPost)
	r.Get("/trash/thumbnail", handleTrashThumbnail)
	r.Get("/cache-budget", handleCacheBudgetGet)
	r.Post("/cache-budget", handleCacheBudgetPost)
	r.Get("/converter", handleMediaConversionGet)
	r.Post("/converter", handleMediaConversionPost)
	r.Get("/restoration", handleImageRestorationGet)
	r.Post("/restoration", handleImageRestorationPost)
	r.Post("/upscale", handleImageUpscalePost)
	r.Get("/upscale-restore", handleImageUpscaleRestoreGet)
	r.Post("/upscale-restore", handleImageUpscaleRestorePost)
	r.Get("/file/{fileId}/open", handleMediaFileOpen)
	r.Get("/upscaler-config", rs.MediaUpscalingConfig)
	r.Post("/upscaler-config", rs.MediaUpscalingConfigUpdate)

	r.Route("/visual-similarity", func(r chi.Router) {
		r.Get("/status", rs.VisualSimilarityStatus)
		r.Get("/remote-config", rs.VisualSimilarityRemoteConfig)
		r.Post("/remote-config", rs.VisualSimilarityRemoteConfigUpdate)
		r.Post("/download", rs.VisualSimilarityDownload)
		r.Post("/delete", rs.VisualSimilarityDelete)
		r.Post("/index", rs.VisualSimilarityIndexImages)
		r.Get("/clusters", rs.ImageSimilarityClusters)
		r.Post("/clusters/copy-metadata", rs.CopySimilarityClusterMetadata)
		r.Get("/camie/status", rs.CamieStatus)
		r.Post("/camie/install", rs.ModelInstall)
		r.Post("/camie/delete", rs.ModelDelete)
		r.Get("/pixai/status", rs.PixaiStatus)
		r.Post("/pixai/install", rs.ModelInstall)
		r.Post("/pixai/delete", rs.ModelDelete)
		r.Get("/camie/config", rs.CamieConfig)
		r.Post("/camie/config", rs.CamieConfigUpdate)
		r.Post("/camie/tag", rs.CamieTagImagesV2)
		r.Post("/bulk-tag", rs.BulkTagImages)
	})

	r.Get("/metadata-health", rs.MetadataHealthComplete)

	r.Route("/{imageId}", func(r chi.Router) {
		r.Use(rs.ImageCtx)

		r.Get("/image", rs.Image)
		r.Get("/storage-canary", rs.StorageShadowCanary)
		r.Get("/thumbnail", rs.Thumbnail)
		r.Get("/preview", rs.Preview)
		r.Get("/booru-metadata", rs.ImageBooruMetadata)
		r.Get("/local-metadata", rs.ImageLocalMetadata)
		r.Get("/filename-tokens", rs.ImageFilenameTokens)
		r.Get("/library-similarity-metadata", rs.ImageLibrarySimilarityMetadata)
		r.Get("/more-like-this", rs.ImageMoreLikeThis)
		r.Post("/camie-tags", rs.ImageCamiePredictions)
		r.Post("/eva02-tags", rs.ImageEva02Predictions)
		r.Post("/pixai-tags", rs.PixaiPredictions)
		r.Post("/knowledge-tags", rs.ImageKnowledgeTagsWithLocalPriorityV2)
	})

	return r
}

func (rs imageRoutes) Thumbnail(w http.ResponseWriter, r *http.Request) {
	img := r.Context().Value(imageKey).(*models.Image)
	numericID, _ := strconv.Atoi(chi.URLParam(r, "imageId"))
	shadowRequest, selected, err := storageShadowNativeRequest(r, numericID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if selected {
		rs.storageShadowServe(w, shadowRequest, true, false)
		return
	}
	rs.serveThumbnail(w, r, img, nil)
}

// A queue preview must be browser-readable even if a user's normal Stash
// thumbnail preferences select JXL, AVIF or an animated format.
func thumbnailEncodingForUploadPreview(r *http.Request, format string, quality int) (string, int, bool) {
	if r.URL.Query().Get("uploadPreview") == "jpeg" {
		return "jpg", 70, true
	}
	return format, quality, false
}

func (rs imageRoutes) serveThumbnail(w http.ResponseWriter, r *http.Request, img *models.Image, modTime *time.Time) {
	mgr := manager.GetInstance()
	format, quality, uploadPreviewJPEG := thumbnailEncodingForUploadPreview(
		r, mgr.Config.GetImageThumbnailFormat(), mgr.Config.GetImageThumbnailQuality(),
	)
	animated := false
	if f := img.Files.Primary(); f != nil {
		var detectionError error
		animated, detectionError = image.IsAnimatedSource(f)
		if detectionError != nil {
			logger.Warnf("cannot detect animation for image %s: %v", img.Path, detectionError)
		}
	}
	if animated && !uploadPreviewJPEG {
		if mgr.Config.IsExperimentalAnimatedThumbnailEnabled() {
			format = "webp"
			quality = mgr.Config.GetAnimatedThumbnailQuality()
		} else {
			// Keep native animation behavior even when static image compression is enabled.
			format, quality = "jpg", 70
		}
	}
	// A small static original is its own thumbnail: serving it costs no
	// encode and no cache file, and it looks the same in the grid.
	if !uploadPreviewJPEG && !animated && image.ReuseOriginalAsThumbnail(img.Files.Primary(), mgr.Config.GetThumbnailReuseOriginalMax()) {
		const useDefault = true
		rs.serveImage(w, r, img, useDefault)
		return
	}
	// Only a format the experimental switch selected must fail loudly; the
	// default WebP falls back to JPEG if this FFmpeg/libvips cannot write it.
	explicitFormat := mgr.Config.IsExperimentalImageThumbnailEnabled() || (animated && mgr.Config.IsExperimentalAnimatedThumbnailEnabled())
	width := models.DefaultGthumbWidth
	filepath := mgr.Paths.Generated.GetThumbnailPathForEncoding(img.Checksum, width, format, quality)
	if !uploadPreviewJPEG && !animated && mgr.Config.IsExperimentalImageThumbnailEnabled() {
		width = mgr.Config.GetExperimentalThumbnailResolution()
		filepath = mgr.Paths.Generated.GetExperimentalThumbnailProfilePath(
			img.Checksum, width, format, quality,
			mgr.Config.GetExperimentalThumbnailMode(),
			mgr.Config.GetExperimentalThumbnailMinQuality(),
			mgr.Config.GetExperimentalThumbnailBudget(),
		)
	}
	if !uploadPreviewJPEG && animated && mgr.Config.IsExperimentalAnimatedThumbnailEnabled() {
		width = mgr.Config.GetExperimentalAnimatedThumbnailResolution()
		filepath = mgr.Paths.Generated.GetAnimatedThumbnailPathForEncoding(img.Checksum, width, quality)
	}
	if mgr.Config.IsExperimentalImageThumbnailEnabled() || mgr.Config.IsExperimentalAnimatedThumbnailEnabled() {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	}

	// if the thumbnail doesn't exist, encode on the fly
	exists, _ := fsutil.FileExists(filepath)
	if !exists && !explicitFormat && !uploadPreviewJPEG && format == config.DefaultImageThumbnailFormat {
		// An earlier WebP failure left a JPEG thumbnail; serve it instead of
		// retrying the encode on every request.
		jpegPath := mgr.Paths.Generated.GetThumbnailPathForEncoding(img.Checksum, width, "jpg", 70)
		if jpegExists, _ := fsutil.FileExists(jpegPath); jpegExists {
			filepath, format, exists = jpegPath, "jpg", true
		}
	}
	if exists {
		switch format {
		case "jxl":
			w.Header().Set("Content-Type", "image/jxl")
		case "avif":
			w.Header().Set("Content-Type", "image/avif")
		}
		if modTime == nil {
			utils.ServeStaticFile(w, r, filepath)
		} else {
			utils.ServeStaticFileModTime(w, r, filepath, *modTime)
		}
	} else {
		const useDefault = true
		f := img.Files.Primary()
		if f == nil {
			rs.serveImage(w, r, img, useDefault)
			return
		}

		// use the image thumbnail generate wait group to limit the number of concurrent thumbnail generation tasks
		wg := &mgr.ImageThumbnailGenerateWaitGroup
		wg.Add()
		defer wg.Done()

		clipPreviewOptions := image.ClipPreviewOptions{
			InputArgs:  manager.GetInstance().Config.GetTranscodeInputArgs(),
			OutputArgs: manager.GetInstance().Config.GetTranscodeOutputArgs(),
			Preset:     manager.GetInstance().Config.GetPreviewPreset().String(),
		}

		encoder := image.NewThumbnailEncoder(mgr.FFMpeg, mgr.FFProbe, clipPreviewOptions)
		encoder.ThumbnailFormat = format
		encoder.ThumbnailQuality = quality
		var data []byte
		var err error
		switch {
		case !uploadPreviewJPEG && animated && mgr.Config.IsExperimentalAnimatedThumbnailEnabled():
			data, err = encoder.GetAnimatedThumbnail(f, width, quality)
		case !uploadPreviewJPEG && !animated && mgr.Config.IsExperimentalImageThumbnailEnabled() && mgr.Config.GetExperimentalThumbnailMode() == "adaptive":
			nativePath := mgr.Paths.Generated.GetThumbnailPath(img.Checksum, models.DefaultGthumbWidth)
			data, _, err = encoder.GetAdaptiveThumbnail(
				r.Context(), f, width, mgr.Config.GetExperimentalThumbnailMinQuality(),
				mgr.Config.GetExperimentalThumbnailBudget(), nativePath,
			)
		default:
			data, err = encoder.GetThumbnail(f, width)
			if err != nil && format == config.DefaultImageThumbnailFormat && !explicitFormat && !uploadPreviewJPEG && !errors.Is(err, image.ErrNotSupportedForThumbnail) && !errors.Is(err, fs.ErrNotExist) {
				logger.Warnf("WebP thumbnail failed for %s, using JPEG: %v", f.Base().Path, err)
				format, quality = "jpg", 70
				filepath = mgr.Paths.Generated.GetThumbnailPathForEncoding(img.Checksum, width, format, quality)
				encoder.ThumbnailFormat, encoder.ThumbnailQuality = format, quality
				data, err = encoder.GetThumbnail(f, width)
			}
		}
		if err != nil {
			// don't log for unsupported image format
			if !errors.Is(err, image.ErrNotSupportedForThumbnail) && !errors.Is(err, fs.ErrNotExist) {
				logger.Errorf("error generating thumbnail for %s: %v", f.Base().Path, err)

				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					logger.Errorf("stderr: %s", string(exitErr.Stderr))
				}
			}

			// An explicitly selected experimental codec must never silently
			// fall back to source media or another thumbnail format.
			if format != "jpg" && explicitFormat {
				http.Error(w, "failed to generate selected "+format+" thumbnail: "+err.Error(), http.StatusUnprocessableEntity)
				return
			}
			if uploadPreviewJPEG {
				// Do not send a JXL/HEIC original to a browser that cannot
				// decode it; the queue will show a clear unavailable state.
				http.Error(w, "JPEG upload preview could not be generated", http.StatusUnprocessableEntity)
				return
			}
			// Legacy JPEG keeps its original fallback behavior.
			rs.serveImage(w, r, img, useDefault)
			return
		}

		// write the generated thumbnail to disk if enabled
		if mgr.Config.IsWriteImageThumbnails() {
			logger.Debugf("writing thumbnail to disk: %s", img.Path)
			if err := fsutil.WriteFile(filepath, data); err == nil {
				utils.ServeStaticFile(w, r, filepath)
				return
			}
			logger.Errorf("error writing thumbnail for image %s: %v", img.Path, err)
		}
		switch format {
		case "jxl":
			w.Header().Set("Content-Type", "image/jxl")
		case "avif":
			w.Header().Set("Content-Type", "image/avif")
		case "webp":
			w.Header().Set("Content-Type", "image/webp")
		default:
			w.Header().Set("Content-Type", "image/jpeg")
		}
		utils.ServeStaticContent(w, r, data)
	}
}

func (rs imageRoutes) Preview(w http.ResponseWriter, r *http.Request) {
	img := r.Context().Value(imageKey).(*models.Image)
	mgr := manager.GetInstance()
	filepath := mgr.Paths.Generated.GetClipPreviewPathForEncoding(img.Checksum, models.DefaultGthumbWidth, mgr.Config.GetClipPreviewFormat(), mgr.Config.GetClipPreviewQuality())
	if mgr.Config.IsExperimentalClipPreviewEnabled() {
		filepath = mgr.Paths.Generated.GetExperimentalClipPreviewPath(img.Checksum, models.DefaultGthumbWidth, mgr.Config.GetClipPreviewFormat(), mgr.Config.GetClipPreviewQuality())
	}
	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	utils.ServeStaticFile(w, r, filepath)
}

func (rs imageRoutes) Image(w http.ResponseWriter, r *http.Request) {
	i := r.Context().Value(imageKey).(*models.Image)
	numericID, _ := strconv.Atoi(chi.URLParam(r, "imageId"))
	shadowRequest, selected, err := storageShadowNativeRequest(r, numericID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if selected {
		rs.storageShadowServe(w, shadowRequest, false, false)
		return
	}
	const useDefault = false
	rs.serveImage(w, r, i, useDefault)
}

// placeholderAllowed is false for callers with a preview of their own to show
// (the Booru browser) when an Image's or Video's file or cover is missing.
func placeholderAllowed(r *http.Request) bool {
	return r.URL.Query().Get("placeholder") != "false"
}

func (rs imageRoutes) serveImage(w http.ResponseWriter, r *http.Request, i *models.Image, useDefault bool) {
	if i.Files.Primary() != nil {
		err := i.Files.Primary().Base().Serve(&file.OsFS{}, w, r)
		if err == nil {
			return
		}

		if !useDefault {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		// backwards compatibility - fallback to original image instead
		logger.Debugf("Error serving %s: %v", i.DisplayName(), err)
	}

	if !useDefault {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}

	if !placeholderAllowed(r) {
		http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		return
	}

	// fallback to default image
	image := static.ReadAll(static.DefaultImageImage)
	utils.ServeImage(w, r, image)
}

func (rs imageRoutes) ImageCtx(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		imageIdentifierQueryParam := chi.URLParam(r, "imageId")
		imageID, _ := strconv.Atoi(imageIdentifierQueryParam)

		var image *models.Image
		_ = rs.withReadTxn(r, func(ctx context.Context) error {
			qb := rs.imageFinder
			if imageID == 0 {
				images, _ := qb.FindByChecksum(ctx, imageIdentifierQueryParam)
				if len(images) > 0 {
					image = images[0]
				}
			} else {
				image, _ = qb.Find(ctx, imageID)
			}

			if image != nil {
				if err := image.LoadPrimaryFile(ctx, rs.fileGetter); err != nil {
					if !errors.Is(err, context.Canceled) {
						logger.Errorf("error loading primary file for image %d: %v", imageID, err)
					}
					// set image to nil so that it doesn't try to use the primary file
					image = nil
				}
			}

			return nil
		})
		if image == nil {
			http.Error(w, http.StatusText(404), 404)
			return
		}

		ctx := context.WithValue(r.Context(), imageKey, image)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
