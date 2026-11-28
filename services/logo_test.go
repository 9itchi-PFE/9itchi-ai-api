package services

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"testing"

	"9itchi-ai-api/core"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/repositories"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var pngLogo = &api.ParseImage{MediaType: "image/png", Data: base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nxx"))}

func TestLocateLogo(t *testing.T) {
	ctx := context.Background()
	llm := &visionLLM{fakeLLM: fakeLLM{reply: "```json\n{\"found\":true,\"box_2d\":[50,100,150,400]}\n```"}}
	svc := NewAiService(repositories.NewAiRepository(), llm)
	res, apiErr := svc.LocateLogo(ctx, api.LocateLogoRequest{Company: " Novapay ", Image: pngLogo})
	require.Nil(t, apiErr)
	assert.True(t, res.Found)
	assert.Equal(t, []int{100, 50, 400, 150}, res.Box, "box_2d [ymin,xmin,ymax,xmax] becomes [x0,y0,x1,y1]")
	assert.Equal(t, locateLogoSystem, llm.system)
	assert.Contains(t, llm.prompt, `"Novapay"`)
	assert.Equal(t, "image/png", llm.img.MediaType)

	cases := map[string]struct {
		reply string
		found bool
		box   []int
	}{
		"not found":         {`{"found":false}`, false, nil},
		"found without box": {`{"found":true}`, false, nil},
		"clamped":           {`{"found":true,"box_2d":[-20,-5,120.4,1300]}`, true, []int{0, 0, 1000, 120}},
		"zero size":         {`{"found":true,"box_2d":[100,200,100,300]}`, false, nil},
		"inverted":          {`{"found":true,"box_2d":[300,200,100,400]}`, false, nil},
		"whole page":        {`{"found":true,"box_2d":[0,0,800,800]}`, false, nil},
		"three numbers":     {`{"found":true,"box_2d":[0,0,100]}`, false, nil},
	}
	for name, tc := range cases {
		llm.reply = tc.reply
		res, apiErr := svc.LocateLogo(ctx, api.LocateLogoRequest{Company: "Novapay", Image: pngLogo})
		require.Nil(t, apiErr, name)
		assert.Equal(t, tc.found, res.Found, name)
		assert.Equal(t, tc.box, res.Box, name)
	}

	llm.reply = "no idea"
	_, apiErr = svc.LocateLogo(ctx, api.LocateLogoRequest{Company: "Novapay", Image: pngLogo})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code, "an unreadable reply is a provider error")
}

func TestLogoErrors(t *testing.T) {
	ctx := context.Background()
	llm := &visionLLM{fakeLLM: fakeLLM{reply: `{"found":false,"match":false}`}}
	svc := NewAiService(repositories.NewAiRepository(), llm)
	call := func(s AiService, company string, img *api.ParseImage) [2]int {
		var codes [2]int
		if _, e := s.LocateLogo(ctx, api.LocateLogoRequest{Company: company, Image: img}); e != nil {
			codes[0] = e.Code
		}
		if _, e := s.CheckLogo(ctx, api.CheckLogoRequest{Company: company, Image: img}); e != nil {
			codes[1] = e.Code
		}
		return codes
	}
	bad := http.StatusBadRequest
	assert.Equal(t, [2]int{bad, bad}, call(svc, "  ", pngLogo), "blank company")
	assert.Equal(t, [2]int{bad, bad}, call(svc, "Acme", &api.ParseImage{MediaType: "image/png", Data: "%%%"}), "not base64")
	assert.Equal(t, [2]int{bad, bad}, call(svc, "Acme", &api.ParseImage{MediaType: "image/jpeg", Data: pngLogo.Data}), "png sent as jpeg")
	big := &api.ParseImage{MediaType: "image/png", Data: base64.StdEncoding.EncodeToString(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, api.MaxImageBytes)...))}
	tooLarge := http.StatusRequestEntityTooLarge
	assert.Equal(t, [2]int{tooLarge, tooLarge}, call(svc, "Acme", big))

	unavailable := http.StatusServiceUnavailable
	assert.Equal(t, [2]int{unavailable, unavailable}, call(newSvc(&fakeLLM{reply: "{}"}), "Acme", pngLogo), "a provider without vision")
	llm.err = core.ErrNoProvider
	assert.Equal(t, [2]int{unavailable, unavailable}, call(svc, "Acme", pngLogo))
	llm.err = errors.New("down")
	assert.Equal(t, [2]int{http.StatusBadGateway, http.StatusBadGateway}, call(svc, "Acme", pngLogo))
}

func TestCheckLogo(t *testing.T) {
	ctx := context.Background()
	llm := &visionLLM{fakeLLM: fakeLLM{reply: `Sure: {"match":true}`}}
	svc := NewAiService(repositories.NewAiRepository(), llm)
	res, apiErr := svc.CheckLogo(ctx, api.CheckLogoRequest{Company: "Novapay", Domain: " novapay.tn ", Image: pngLogo})
	require.Nil(t, apiErr)
	assert.True(t, res.Match)
	assert.Equal(t, checkLogoSystem, llm.system)
	assert.Contains(t, llm.prompt, `"Novapay"`)
	assert.Contains(t, llm.prompt, `"novapay.tn"`)

	llm.reply = `{"match":false}`
	res, apiErr = svc.CheckLogo(ctx, api.CheckLogoRequest{Company: "Novapay", Image: pngLogo})
	require.Nil(t, apiErr)
	assert.False(t, res.Match)
	assert.NotContains(t, llm.prompt, "domain", "no domain, no hint")

	llm.reply = "maybe"
	_, apiErr = svc.CheckLogo(ctx, api.CheckLogoRequest{Company: "Novapay", Image: pngLogo})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)
}
