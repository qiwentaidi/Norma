package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOpenAIMessagesCarryImageContentParts(t *testing.T) {
	msgs := []Message{{
		Role: RoleUser,
		Content: []ContentBlock{
			TextBlock("describe this"),
			ImageBlock("data:image/png;base64,AAAA"),
		},
	}}
	out := toOpenAIMessages("", msgs)
	if len(out) != 1 || out[0].Role != "user" {
		t.Fatalf("unexpected messages: %+v", out)
	}
	if len(out[0].Parts) != 2 || out[0].Parts[0].Type != "text" || out[0].Parts[1].Type != "image_url" {
		t.Fatalf("image content parts not built: %+v", out[0].Parts)
	}
	if out[0].Parts[1].ImageURL == nil || out[0].Parts[1].ImageURL.URL != "data:image/png;base64,AAAA" {
		t.Fatalf("image url not preserved: %+v", out[0].Parts[1].ImageURL)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	want := `"content":[{"type":"text","text":"describe this"},{"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}}]`
	if !strings.Contains(string(raw), want) {
		t.Fatalf("image content array missing from wire JSON: %s", raw)
	}
}

func TestTextOnlyUserMessageKeepsStringContent(t *testing.T) {
	raw, err := json.Marshal(toOpenAIMessages("", []Message{UserText("hello")}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"content":"hello"`) {
		t.Fatalf("text-only content changed shape: %s", raw)
	}
	if strings.Contains(string(raw), `"type":"image_url"`) {
		t.Fatalf("unexpected image part in text-only request: %s", raw)
	}
}

func TestImageBlockJSONPersistsURL(t *testing.T) {
	raw, err := json.Marshal(ImageBlock("https://example.com/a.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"type":"image"`) || !strings.Contains(string(raw), `"image_url":"https://example.com/a.png"`) {
		t.Fatalf("image block did not serialize: %s", raw)
	}
}

func TestProvidersWithoutImageSupportRejectImages(t *testing.T) {
	req := CompletionRequest{Messages: []Message{{
		Role: RoleUser,
		Content: []ContentBlock{
			TextBlock("describe"),
			ImageBlock("https://example.com/a.png"),
		},
	}}}
	if _, err := (&anthropicProvider{}).buildBody(req, false); err == nil || !strings.Contains(err.Error(), "image input is not supported") {
		t.Fatalf("anthropic provider did not reject image input: %v", err)
	}
	if _, err := (&openaiResponsesProvider{}).buildBody(req, false); err == nil || !strings.Contains(err.Error(), "image input is not supported") {
		t.Fatalf("openai responses provider did not reject image input: %v", err)
	}
}
