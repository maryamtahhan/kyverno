package internal

import (
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	"github.com/kyverno/kyverno/pkg/config"
	apiutils "github.com/kyverno/kyverno/pkg/utils/api"
	image "github.com/kyverno/kyverno/pkg/utils/image"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ImageExtractor handles extraction of image references from any Kubernetes resource
type ImageExtractor struct {
	logger logr.Logger
}

// ImageReference represents an image found in a resource with its JSONPath location
type ImageReference struct {
	Image    apiutils.ImageInfo
	JSONPath string
}

// ExtractImages discovers all image references in a Kubernetes resource
func (ie *ImageExtractor) ExtractImages(resource *unstructured.Unstructured) ([]ImageReference, error) {
	var images []ImageReference

	// Extract images recursively from the resource
	err := ie.extractImagesRecursive(resource.Object, "", &images)
	if err != nil {
		return nil, err
	}

	return images, nil
}

// extractImagesRecursive walks through the resource structure looking for image fields
func (ie *ImageExtractor) extractImagesRecursive(obj interface{}, basePath string, images *[]ImageReference) error {
	switch v := obj.(type) {
	case map[string]interface{}:
		for key, value := range v {
			currentPath := ie.buildJSONPath(basePath, key)

			// Check if this is an image field
			if ie.isImageField(key, value) {
				if imageStr, ok := value.(string); ok && imageStr != "" {
					imageInfo, err := image.GetImageInfo(imageStr, config.NewDefaultConfiguration(false))
					if err != nil {
						ie.logger.V(4).Info("failed to parse image", "image", imageStr, "path", currentPath, "error", err)
						continue
					}
					*images = append(*images, ImageReference{
						Image: apiutils.ImageInfo{
							ImageInfo: *imageInfo,
							Pointer:   currentPath,
						},
						JSONPath: currentPath,
					})
				}
			} else {
				// Recursively check nested objects
				if err := ie.extractImagesRecursive(value, currentPath, images); err != nil {
					return err
				}
			}
		}
	case []interface{}:
		for i, item := range v {
			indexPath := ie.buildJSONPath(basePath, i)
			if err := ie.extractImagesRecursive(item, indexPath, images); err != nil {
				return err
			}
		}
	}

	return nil
}

// isImageField determines if a field likely contains an image reference
func (ie *ImageExtractor) isImageField(key string, value interface{}) bool {
	if _, ok := value.(string); !ok {
		return false
	}

	// Common image field names
	imageFieldNames := []string{
		"image",
		"containerImage",
		"initImage",
		"baseImage",
		"sourceImage",
		"targetImage",
		"repository",
	}

	lowerKey := strings.ToLower(key)
	for _, imageName := range imageFieldNames {
		if lowerKey == imageName || strings.HasSuffix(lowerKey, imageName) {
			return true
		}
	}

	return false
}

// buildJSONPath constructs a JSONPath from components
func (ie *ImageExtractor) buildJSONPath(basePath string, key interface{}) string {
	if basePath == "" {
		if str, ok := key.(string); ok {
			return str
		}
		if idx, ok := key.(int); ok {
			return fmt.Sprintf("[%d]", idx)
		}
	}

	if str, ok := key.(string); ok {
		return fmt.Sprintf("%s.%s", basePath, str)
	}
	if idx, ok := key.(int); ok {
		return fmt.Sprintf("%s[%d]", basePath, idx)
	}

	return basePath
}
