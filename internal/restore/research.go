package restore

import (
	"context"
	"errors"
	"fmt"

	claude "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/manzanit0/athenaeum/internal/web"
)

// What a search of the web costs and may take.
const (
	// searchPrice is what Anthropic charges for one search, in dollars.
	searchPrice = 0.01
	// searchOutput is the most tokens the model writes around a search.
	searchOutput = 2048
	// maxHits is how many results of a search are listed.
	maxHits = 8
)

// searchInstruction is what the model that runs a search is told.
const searchInstruction = `You run one search of the web for a program, which reads the list of results itself and nothing you write. Search once, for exactly the words you are given, and then reply with the one word "Done".`

// research is the web as Anthropic's search and this program's own
// reader of pages show it.
type research struct {
	web.Reader
	// client reaches Anthropic.
	client claude.Client
	// model is the model that runs the searches.
	model string
}

// Research returns the web for the language model to look a book up
// on: searches are run by the model called name, reached with the API
// key key, and pages are read by this program.
func Research(key, name string) web.Research {
	return &research{client: claude.NewClient(option.WithAPIKey(key)), model: name}
}

// Search implements web.Research.
func (r *research) Search(ctx context.Context, query string) ([]web.Hit, float64, error) {
	resp, err := r.client.Messages.New(ctx, claude.MessageNewParams{
		Model:        claude.Model(r.model),
		MaxTokens:    searchOutput,
		System:       []claude.TextBlockParam{{Text: searchInstruction}},
		OutputConfig: claude.OutputConfigParam{Effort: claude.OutputConfigEffortLow},
		Messages:     []claude.MessageParam{claude.NewUserMessage(claude.NewTextBlock(query))},
		Tools: []claude.ToolUnionParam{{OfWebSearchTool20260209: &claude.WebSearchTool20260209Param{
			MaxUses: claude.Int(1),
			// Asked for directly, the results come back as a list this program can read.
			AllowedCallers: []string{"direct"},
		}}},
	})
	if err != nil {
		return nil, 0, fmt.Errorf("the web could not be searched: %w", err)
	}
	cost := float64(resp.Usage.ServerToolUse.WebSearchRequests) * searchPrice
	if p, ok := prices[r.model]; ok {
		cost += (float64(resp.Usage.InputTokens)*p.input + float64(resp.Usage.CacheReadInputTokens)*p.input*0.1 +
			float64(resp.Usage.CacheCreationInputTokens)*p.input*1.25 + float64(resp.Usage.OutputTokens)*p.output) / 1e6
	}
	if resp.StopReason == claude.StopReasonRefusal {
		return nil, cost, errors.New("the search was declined")
	}
	var hits []web.Hit
	for _, block := range resp.Content {
		found, ok := block.AsAny().(claude.WebSearchToolResultBlock)
		if !ok {
			continue
		}
		// A search that failed holds the reason in place of the list.
		if found.Content.ErrorCode != "" {
			return nil, cost, fmt.Errorf("the web could not be searched: %s", found.Content.ErrorCode)
		}
		for _, result := range found.Content.AsWebSearchResultBlockArray() {
			if len(hits) < maxHits {
				hits = append(hits, web.Hit{Title: result.Title, URL: result.URL})
			}
		}
	}
	return hits, cost, nil
}
