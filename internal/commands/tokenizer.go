package commands

import (
	"regexp"
	"sync"

	"github.com/tiktoken-go/tokenizer"
)

// Keep the synchronous third-party BPE work bounded for recorded rollout text.
const maxTokenEstimateBytes = 8 << 10

var modelEncoding = regexp.MustCompile(`\A(?:gpt-5(?:[.-][a-z0-9.-]+)?|gpt-4\.1(?:-[a-z0-9.-]+)?|gpt-4o(?:-[a-z0-9.-]+)?|o[13](?:-[a-z0-9.-]+)?|o4-mini(?:-[a-z0-9.-]+)?)\z`)
var openAIEncoding = sync.OnceValues(func() (tokenizer.Codec, error) {
	return tokenizer.Get(tokenizer.O200kBase)
})
var codecMutex sync.Mutex

func estimateTokens(model string, segments []string) (*int, *string, bool) {
	if !modelEncoding.MatchString(model) {
		return nil, nil, false
	}
	bytes := 0
	for _, text := range segments {
		bytes += len(text)
		if bytes > maxTokenEstimateBytes {
			return nil, nil, true
		}
	}
	codec, err := openAIEncoding()
	if err != nil {
		return nil, nil, true
	}
	codecMutex.Lock()
	defer codecMutex.Unlock()
	count := 0
	for _, text := range segments {
		n, err := codec.Count(text)
		if err != nil {
			return nil, nil, true
		}
		count += n
	}
	encoding := string(tokenizer.O200kBase)
	return &count, &encoding, false
}
