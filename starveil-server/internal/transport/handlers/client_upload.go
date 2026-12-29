package handlers

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"

	"github.com/RemotePinee/starveil-server/internal/platform/storage"
)

// 客户端头像/提现码上传限制：只接受真实可解码的 jpeg/png/webp，并重新编码落盘。
const maxClientImageBytes = 2 << 20

var errInvalidClientImage = errors.New("只支持有效的 jpeg/png/webp 图片")

type clientImage struct {
	data        []byte
	ext         string
	contentType string
}

// normalizeClientImage 不信任 multipart 的 Content-Type/文件名：先限制体积与像素，
// 再按实际内容解码、缩放、重编码，剥离 EXIF 等附加数据，返回服务端确定的格式。
func normalizeClientImage(src io.Reader) (clientImage, error) {
	raw, err := io.ReadAll(io.LimitReader(src, maxClientImageBytes+1))
	if err != nil {
		return clientImage{}, errors.New("读取图片失败")
	}
	if len(raw) == 0 || len(raw) > maxClientImageBytes {
		return clientImage{}, errInvalidClientImage
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !isClientImageFormat(format) {
		return clientImage{}, errInvalidClientImage
	}
	if err := checkImagePixels(cfg.Width, cfg.Height); err != nil {
		return clientImage{}, err
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return clientImage{}, errInvalidClientImage
	}
	normalized := fitLongEdge(decoded, maxLongEdge)
	ext, contentType := ".jpg", "image/jpeg"
	if hasAlpha(normalized) {
		ext, contentType = ".webp", "image/webp"
	}
	var out bytes.Buffer
	if err := encodeImage(&out, normalized, ext); err != nil {
		return clientImage{}, errors.New("图片处理失败")
	}
	return clientImage{data: out.Bytes(), ext: ext, contentType: contentType}, nil
}

func isClientImageFormat(format string) bool {
	switch format {
	case "jpeg", "png", "webp":
		return true
	default:
		return false
	}
}

func putClientImage(ctx context.Context, store storage.Store, key string, img clientImage) error {
	if err := store.Put(ctx, key, bytes.NewReader(img.data), img.contentType); err != nil {
		return errors.New("保存文件失败")
	}
	return nil
}
