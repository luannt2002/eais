package contracts

import (
	"strings"
	"testing"
)

func TestMediaCapabilitiesAndAttachmentValidation(t *testing.T) {
	for _, k := range []MediaKind{MediaImage, MediaFile, MediaAudio, MediaVideo} {
		if !k.Valid() {
			t.Errorf("MediaKind(%q) expected valid", k)
		}
	}
	if MediaKind("exe").Valid() {
		t.Fatal("invalid MediaKind must return false")
	}
	for _, k := range []OutputKind{OutputText, OutputImage, OutputFile, OutputVideo} {
		if !k.Valid() {
			t.Errorf("OutputKind(%q) expected valid", k)
		}
	}
	if OutputKind("binary").Valid() {
		t.Fatal("invalid OutputKind must return false")
	}

	def := DefaultBotCapabilities()
	if !def.Input.Text || !def.Output.Text || def.Input.Image || def.Output.Image {
		t.Fatalf("unexpected DefaultBotCapabilities: %+v", def)
	}
	caps := BotCapabilities{
		Input:  InputCapabilities{Image: true, File: true, Audio: true},
		Output: OutputCapabilities{Image: true, File: true, Video: true},
	}.Normalized()
	if !caps.Input.Text || !caps.Output.Text {
		t.Fatal("Normalized must enforce Text=true")
	}
	if !caps.AllowsInput(MediaImage) || !caps.AllowsInput(MediaFile) || !caps.AllowsInput(MediaAudio) || caps.AllowsInput(MediaVideo) {
		t.Fatal("unexpected AllowsInput results")
	}
	if !caps.AllowsOutput("") || !caps.AllowsOutput(OutputText) || !caps.AllowsOutput(OutputImage) || !caps.AllowsOutput(OutputFile) || !caps.AllowsOutput(OutputVideo) || caps.AllowsOutput(OutputKind("other")) {
		t.Fatal("unexpected AllowsOutput results")
	}

	validCases := []Attachment{
		{Kind: MediaImage, URL: "https://cdn.example.com/a.png"},
		{Kind: MediaFile, DataURI: "data:text/plain;base64,aGk="},
		{Kind: MediaAudio, Text: "transcript"},
	}
	for _, a := range validCases {
		if err := a.Validate(); err != nil {
			t.Errorf("expected valid attachment %+v, got %v", a, err)
		}
	}

	invalidCases := []Attachment{
		{Kind: MediaKind("bad"), Text: "x"},
		{Kind: MediaImage},
		{Kind: MediaImage, URL: "http://insecure.example.com/a.png"},
		{Kind: MediaImage, URL: "https://user:pass@cdn.example.com/a.png"},
		{Kind: MediaImage, URL: "https://cdn.example.com/" + strings.Repeat("a", MaxAttachmentURLBytes)},
		{Kind: MediaFile, DataURI: "not-a-data-uri"},
		{Kind: MediaFile, DataURI: "data:text/plain;base64," + strings.Repeat("a", MaxAttachmentDataURI)},
	}
	for _, a := range invalidCases {
		if err := a.Validate(); err == nil || FaultOf(err) != FaultInput {
			t.Errorf("expected FaultInput for %+v, got %v", a, err)
		}
	}
}
