package contracts

import (
	"fmt"
	"net/url"
	"strings"
)

type MediaKind string

const (
	MediaImage MediaKind = "image"
	MediaFile  MediaKind = "file"
	MediaAudio MediaKind = "audio"
	MediaVideo MediaKind = "video"
)

func (k MediaKind) Valid() bool {
	switch k {
	case MediaImage, MediaFile, MediaAudio, MediaVideo:
		return true
	default:
		return false
	}
}

type OutputKind string

const (
	OutputText  OutputKind = "text"
	OutputImage OutputKind = "image"
	OutputFile  OutputKind = "file"
	OutputVideo OutputKind = "video"
)

func (k OutputKind) Valid() bool {
	switch k {
	case OutputText, OutputImage, OutputFile, OutputVideo:
		return true
	default:
		return false
	}
}

type InputCapabilities struct {
	Text  bool `json:"text" yaml:"text"`
	Image bool `json:"image" yaml:"image"`
	File  bool `json:"file" yaml:"file"`
	Audio bool `json:"audio" yaml:"audio"`
}

type OutputCapabilities struct {
	Text  bool `json:"text" yaml:"text"`
	Image bool `json:"image" yaml:"image"`
	File  bool `json:"file" yaml:"file"`
	Video bool `json:"video" yaml:"video"`
}

type BotCapabilities struct {
	Input  InputCapabilities  `json:"input" yaml:"input"`
	Output OutputCapabilities `json:"output" yaml:"output"`
}

func DefaultBotCapabilities() BotCapabilities {
	return BotCapabilities{
		Input:  InputCapabilities{Text: true},
		Output: OutputCapabilities{Text: true},
	}
}

func (c BotCapabilities) Normalized() BotCapabilities {
	c.Input.Text = true
	c.Output.Text = true
	return c
}

func (c BotCapabilities) AllowsInput(kind MediaKind) bool {
	switch kind {
	case MediaImage:
		return c.Input.Image
	case MediaFile:
		return c.Input.File
	case MediaAudio:
		return c.Input.Audio
	default:
		return false
	}
}

func (c BotCapabilities) AllowsOutput(kind OutputKind) bool {
	switch kind {
	case "", OutputText:
		return true
	case OutputImage:
		return c.Output.Image
	case OutputFile:
		return c.Output.File
	case OutputVideo:
		return c.Output.Video
	default:
		return false
	}
}

const (
	MaxAttachmentsPerTurn = 4
	MaxAttachmentDataURI  = 10 << 20
	MaxAttachmentURLBytes = 2048
)

type Attachment struct {
	Kind     MediaKind `json:"kind"`
	Name     string    `json:"name,omitempty"`
	MIMEType string    `json:"mime_type,omitempty"`
	URL      string    `json:"url,omitempty"`
	DataURI  string    `json:"data_uri,omitempty"`
	Text     string    `json:"text,omitempty"`
}

func (a Attachment) Validate() error {
	if !a.Kind.Valid() {
		return Errorf(FaultInput, fmt.Sprintf("loại tệp đính kèm không hợp lệ: %q", a.Kind))
	}
	u := strings.TrimSpace(a.URL)
	d := strings.TrimSpace(a.DataURI)
	t := strings.TrimSpace(a.Text)
	if u == "" && d == "" && t == "" {
		return Errorf(FaultInput, "tệp đính kèm thiếu nội dung (url, data_uri hoặc text)")
	}
	if u != "" {
		if len(u) > MaxAttachmentURLBytes {
			return Errorf(FaultInput, "url tệp đính kèm quá dài")
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
			return Errorf(FaultInput, "url tệp đính kèm phải là https hợp lệ và không chứa thông tin đăng nhập")
		}
	}
	if d != "" {
		if len(d) > MaxAttachmentDataURI {
			return Errorf(FaultInput, "data_uri tệp đính kèm vượt quá giới hạn dung lượng")
		}
		if !strings.HasPrefix(d, "data:") {
			return Errorf(FaultInput, "data_uri tệp đính kèm không đúng định dạng data:")
		}
	}
	return nil
}

type MediaObservation struct {
	Kind          MediaKind         `json:"kind"`
	Name          string            `json:"name,omitempty"`
	Model         string            `json:"model,omitempty"`
	OCRText       string            `json:"ocr_text,omitempty"`
	VisualSummary string            `json:"visual_summary,omitempty"`
	Fields        map[string]string `json:"fields,omitempty"`
	Usage         Usage             `json:"usage,omitzero"`
	Blocked       bool              `json:"blocked,omitempty"`
	BlockReason   string            `json:"block_reason,omitempty"`
}

type GeneratedArtifact struct {
	Kind     OutputKind `json:"kind"`
	Name     string     `json:"name,omitempty"`
	MIMEType string     `json:"mime_type,omitempty"`
	URL      string     `json:"url,omitempty"`
}
