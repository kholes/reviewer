package llm

import "testing"

func TestExtractJSONFromFence(t *testing.T) {
	raw := "hello\n```json\n{\"decision\":\"APPROVE\"}\n```\n"
	got, err := ExtractJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"decision":"APPROVE"}` {
		t.Fatalf("got %s", got)
	}
}

func TestGroqRejectsOpenAIKey(t *testing.T) {
	c := NewClient("https://api.groq.com/openai/v1", "sk-proj-test", "llama-3.3-70b-versatile")
	err := c.validate()
	if err == nil {
		t.Fatal("expected groq/openai key mismatch")
	}
}
