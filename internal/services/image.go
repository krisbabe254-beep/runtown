package services

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/h2non/bimg"
)

type ImageService struct{}

type ProcessedImage struct {
	Data     []byte
	Filename string
	Width    int
	Height   int
	Size     int64
}

type ImageProcessingResult struct {
	Original  ProcessedImage
	Large     ProcessedImage
	Medium    ProcessedImage
	Thumbnail ProcessedImage
}

func NewImageService() *ImageService {
	return &ImageService{}
}

// ProcessEventImage processes and optimizes event images
func (i *ImageService) ProcessEventImage(imageData []byte, maxWidth, maxHeight int) ([]byte, error) {
	if maxWidth == 0 {
		maxWidth = 1200
	}
	if maxHeight == 0 {
		maxHeight = 800
	}

	image := bimg.NewImage(imageData)

	// Get image metadata
	size, err := image.Size()
	if err != nil {
		return nil, fmt.Errorf("failed to get image size: %w", err)
	}

	// Calculate new dimensions maintaining aspect ratio
	newWidth := size.Width
	newHeight := size.Height

	if size.Width > maxWidth {
		newWidth = maxWidth
		newHeight = (size.Height * maxWidth) / size.Width
	}

	if newHeight > maxHeight {
		newHeight = maxHeight
		newWidth = (size.Width * maxHeight) / size.Height
	}

	// Process image
	options := bimg.Options{
		Width:   newWidth,
		Height:  newHeight,
		Quality: 85,
		Crop:    false,
		Type:    bimg.JPEG,
	}

	processed, err := image.Process(options)
	if err != nil {
		return nil, fmt.Errorf("failed to process image: %w", err)
	}

	return processed, nil
}

// CreateThumbnail creates a thumbnail version of an image
func (i *ImageService) CreateThumbnail(imageData []byte, size int) ([]byte, error) {
	if size == 0 {
		size = 300
	}

	image := bimg.NewImage(imageData)

	options := bimg.Options{
		Width:   size,
		Height:  size,
		Quality: 80,
		Crop:    true,
		Gravity: bimg.GravityCentre,
		Type:    bimg.JPEG,
	}

	thumbnail, err := image.Process(options)
	if err != nil {
		return nil, fmt.Errorf("failed to create thumbnail: %w", err)
	}

	return thumbnail, nil
}

// ValidateImage checks if the data is a valid image
func (i *ImageService) ValidateImage(imageData []byte) error {
	image := bimg.NewImage(imageData)

	imageType := bimg.DetermineImageType(imageData)
	if imageType == bimg.UNKNOWN {
		return fmt.Errorf("unknown or invalid image format")
	}

	// Check if image can be read
	_, err := image.Size()
	if err != nil {
		return fmt.Errorf("invalid image data: %w", err)
	}

	return nil
}

// ProcessEventImageToWebP processes an image and creates multiple WebP versions
func (i *ImageService) ProcessEventImageToWebP(imageData []byte, baseFilename string) (*ImageProcessingResult, error) {
	// Remove extension and add timestamp
	baseName := strings.TrimSuffix(baseFilename, filepath.Ext(baseFilename))
	
	image := bimg.NewImage(imageData)
	
	// Get original dimensions
	size, err := image.Size()
	if err != nil {
		return nil, fmt.Errorf("failed to get image size: %w", err)
	}

	result := &ImageProcessingResult{}

	// Process original (max 1920x1080, high quality)
	originalProcessed, err := i.processToWebP(imageData, 1920, 1080, 90)
	if err != nil {
		return nil, fmt.Errorf("failed to process original: %w", err)
	}
	result.Original = ProcessedImage{
		Data:     originalProcessed,
		Filename: fmt.Sprintf("%s.webp", baseName),
		Width:    size.Width,
		Height:   size.Height,
		Size:     int64(len(originalProcessed)),
	}

	// Process large (max 1200x800, good quality)
	largeProcessed, err := i.processToWebP(imageData, 1200, 800, 85)
	if err != nil {
		return nil, fmt.Errorf("failed to process large: %w", err)
	}
	result.Large = ProcessedImage{
		Data:     largeProcessed,
		Filename: fmt.Sprintf("%s_large.webp", baseName),
		Size:     int64(len(largeProcessed)),
	}

	// Process medium (max 800x600, medium quality)
	mediumProcessed, err := i.processToWebP(imageData, 800, 600, 80)
	if err != nil {
		return nil, fmt.Errorf("failed to process medium: %w", err)
	}
	result.Medium = ProcessedImage{
		Data:     mediumProcessed,
		Filename: fmt.Sprintf("%s_medium.webp", baseName),
		Size:     int64(len(mediumProcessed)),
	}

	// Process thumbnail (400x300, lower quality)
	thumbnailProcessed, err := i.processToWebP(imageData, 400, 300, 75)
	if err != nil {
		return nil, fmt.Errorf("failed to process thumbnail: %w", err)
	}
	result.Thumbnail = ProcessedImage{
		Data:     thumbnailProcessed,
		Filename: fmt.Sprintf("%s_thumb.webp", baseName),
		Size:     int64(len(thumbnailProcessed)),
	}

	return result, nil
}

// processToWebP converts image to WebP with specified dimensions and quality
func (i *ImageService) processToWebP(imageData []byte, maxWidth, maxHeight, quality int) ([]byte, error) {
	image := bimg.NewImage(imageData)
	
	// Get current size
	size, err := image.Size()
	if err != nil {
		return nil, fmt.Errorf("failed to get image size: %w", err)
	}

	// Calculate new dimensions maintaining aspect ratio
	newWidth, newHeight := i.calculateDimensions(size.Width, size.Height, maxWidth, maxHeight)

	options := bimg.Options{
		Width:   newWidth,
		Height:  newHeight,
		Quality: quality,
		Type:    bimg.WEBP,
		Crop:    false, // Maintain aspect ratio
		Enlarge: false, // Don't enlarge smaller images
	}

	processed, err := image.Process(options)
	if err != nil {
		return nil, fmt.Errorf("failed to process image to WebP: %w", err)
	}

	return processed, nil
}

// calculateDimensions calculates new dimensions maintaining aspect ratio
func (i *ImageService) calculateDimensions(currentWidth, currentHeight, maxWidth, maxHeight int) (int, int) {
	if currentWidth <= maxWidth && currentHeight <= maxHeight {
		return currentWidth, currentHeight
	}

	widthRatio := float64(maxWidth) / float64(currentWidth)
	heightRatio := float64(maxHeight) / float64(currentHeight)
	
	ratio := widthRatio
	if heightRatio < widthRatio {
		ratio = heightRatio
	}

	newWidth := int(float64(currentWidth) * ratio)
	newHeight := int(float64(currentHeight) * ratio)

	return newWidth, newHeight
}

// CropImage crops an image to specified dimensions
func (i *ImageService) CropImage(imageData []byte, x, y, width, height int, outputFormat string) ([]byte, error) {
	image := bimg.NewImage(imageData)
	
	// Validate crop dimensions
	size, err := image.Size()
	if err != nil {
		return nil, fmt.Errorf("failed to get image size: %w", err)
	}
	
	if x+width > size.Width || y+height > size.Height {
		return nil, fmt.Errorf("crop dimensions exceed image bounds")
	}

	// Determine output type
	var outputType bimg.ImageType
	switch strings.ToLower(outputFormat) {
	case "webp":
		outputType = bimg.WEBP
	case "jpeg", "jpg":
		outputType = bimg.JPEG
	case "png":
		outputType = bimg.PNG
	default:
		outputType = bimg.WEBP // Default to WebP
	}

	options := bimg.Options{
		Left:    x,
		Top:     y,
		Width:   width,
		Height:  height,
		Quality: 90,
		Type:    outputType,
		Crop:    true,
	}

	cropped, err := image.Process(options)
	if err != nil {
		return nil, fmt.Errorf("failed to crop image: %w", err)
	}

	return cropped, nil
}
