package controller

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

const defaultSiteContactConfig = `{"enabled":false,"items":[]}`
const maxSiteContactImageBytes = 2 << 20

var siteContactImageDirectory = "site-contact"
var siteContactImageName = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}\.(png|jpg|webp)$`)
var siteContactItemID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type siteContactItem struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	ImageURL string `json:"imageUrl"`
}

type siteContactConfig struct {
	Enabled bool              `json:"enabled"`
	Items   []siteContactItem `json:"items"`
}

func normalizeSiteContactConfig(raw string) (string, error) {
	invalid := errors.New("Invalid site contact configuration")
	var config siteContactConfig
	var fields map[string]any
	if len(raw) > 24*1024 || common.UnmarshalJsonStr(raw, &fields) != nil || len(fields) != 2 || fields["enabled"] == nil || fields["items"] == nil || common.UnmarshalJsonStr(raw, &config) != nil || len(config.Items) > 12 {
		return "", invalid
	}
	if config.Items == nil {
		config.Items = []siteContactItem{}
	}
	seen := make(map[string]bool, len(config.Items))
	for i := range config.Items {
		item := &config.Items[i]
		item.Label = strings.TrimSpace(item.Label)
		item.Value = strings.TrimSpace(item.Value)
		if !siteContactItemID.MatchString(item.ID) || seen[item.ID] || !slices.Contains([]string{"wechat", "email", "phone", "other"}, item.Type) || utf8.RuneCountInString(item.Label) > 40 || utf8.RuneCountInString(item.Value) > 200 || (item.Value == "" && item.ImageURL == "") {
			return "", invalid
		}
		seen[item.ID] = true
		if item.ImageURL != "" {
			filename, ok := strings.CutPrefix(item.ImageURL, "/api/site-contact/image/")
			if !ok || !siteContactImageName.MatchString(filename) {
				return "", invalid
			}
		}
	}
	encoded, err := common.Marshal(config)
	return string(encoded), err
}

func publicSiteContactConfig(raw string) string {
	normalized, err := normalizeSiteContactConfig(raw)
	if err != nil {
		return defaultSiteContactConfig
	}
	return normalized
}

func UploadSiteContactImage(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSiteContactImageBytes+(64<<10))
	if err := c.Request.ParseMultipartForm(maxSiteContactImageBytes + (64 << 10)); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Upload a PNG, JPEG or WebP image up to 2 MB"))
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Upload a PNG, JPEG or WebP image up to 2 MB"))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxSiteContactImageBytes+1))
	if err != nil || len(data) > maxSiteContactImageBytes {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Upload a PNG, JPEG or WebP image up to 2 MB"))
		return
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !slices.Contains([]string{"png", "jpeg", "webp"}, format) {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Upload a PNG, JPEG or WebP image up to 2 MB"))
		return
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > 4096 || config.Height > 4096 {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Image dimensions must not exceed 4096 pixels"))
		return
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Upload a PNG, JPEG or WebP image up to 2 MB"))
		return
	}
	if format == "jpeg" {
		format = "jpg"
	}
	filename := uuid.NewString() + "." + format
	if err := os.MkdirAll(siteContactImageDirectory, 0755); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Unable to save contact image"))
		return
	}
	if err := os.WriteFile(filepath.Join(siteContactImageDirectory, filename), data, 0644); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, common.NewMessage("Unable to save contact image"))
		return
	}
	common.ApiSuccess(c, gin.H{"url": "/api/site-contact/image/" + filename})
}

func GetSiteContactImage(c *gin.Context) {
	filename := c.Param("filename")
	if !siteContactImageName.MatchString(filename) {
		c.Status(http.StatusNotFound)
		return
	}
	file, err := os.Open(filepath.Join(siteContactImageDirectory, filename))
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.Status(http.StatusNotFound)
		return
	}
	contentTypes := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp"}
	c.Header("Content-Type", contentTypes[filepath.Ext(filename)])
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(c.Writer, c.Request, filename, info.ModTime(), file)
}
