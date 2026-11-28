package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

type fakeAi struct {
	services.AiService
	gotParse   api.ParseResumeRequest
	gotRewrite api.RewriteSectionRequest
	gotUser    string
}

func (f *fakeAi) ParseResume(_ context.Context, r api.ParseResumeRequest) (*api.ParseResumeResponse, *models.ApiError) {
	f.gotParse = r
	return &api.ParseResumeResponse{Language: "fr", Missing: []string{}}, nil
}

func (f *fakeAi) RewriteSection(_ context.Context, uid string, r api.RewriteSectionRequest) (*api.RewriteSectionResponse, *models.ApiError) {
	f.gotUser, f.gotRewrite = uid, r
	return &api.RewriteSectionResponse{Suggestions: []string{"s"}}, nil
}

func (f *fakeAi) ATSScore(_ context.Context, _ api.ATSScoreRequest) (*api.ATSScoreResponse, *models.ApiError) {
	return &api.ATSScoreResponse{Score: 50, Total: 2, Matched: []string{"Go"}, Missing: []string{"C"}}, nil
}

func call(h gin.HandlerFunc, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "u1")
	h(c)
	return w
}

func TestParseResumeHandler(t *testing.T) {
	f := &fakeAi{}
	w := call(ParseResume(f), `{"text":"cv"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "cv", f.gotParse.Text)
	assert.Contains(t, w.Body.String(), `"language":"fr"`)

	for _, body := range []string{`{}`, `{bad`, `{"text":"` + strings.Repeat("x", 60001) + `"}`,
		`{"image":{"media_type":"image/gif","data":"R0lG"}}`, `{"image":{"media_type":"image/png"}}`} {
		assert.Equal(t, http.StatusBadRequest, call(ParseResume(f), body).Code, body)
	}

	w = call(ParseResume(f), `{"image":{"media_type":"image/png","data":"AQID"}}`)
	assert.Equal(t, http.StatusOK, w.Code, "an image replaces the text")
	assert.Equal(t, "image/png", f.gotParse.Image.MediaType)
}

func TestRewriteSectionHandler(t *testing.T) {
	f := &fakeAi{}
	w := call(RewriteSection(f), `{"section":"bullet","text":"t","language":"en"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "u1", f.gotUser)
	assert.Equal(t, "en", f.gotRewrite.Language)

	for _, body := range []string{`{"text":"t"}`, `{"section":"title","text":"t"}`, `{"section":"bullet","text":"t","language":"de"}`} {
		assert.Equal(t, http.StatusBadRequest, call(RewriteSection(f), body).Code, body)
	}
}

func TestATSScoreHandler(t *testing.T) {
	w := call(ATSScore(&fakeAi{}), `{"resume":{"skills":["Go"]},"job":{"skills":["Go","C"]}}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"score":50,"total":2,"matched":["Go"],"missing":["C"]}`, w.Body.String())
}

type fakeExtract struct {
	services.AiService
	got api.ExtractOfferRequest
}

func (f *fakeExtract) ExtractOffer(_ context.Context, r api.ExtractOfferRequest) (*api.ExtractedOffer, *models.ApiError) {
	f.got = r
	return &api.ExtractedOffer{IsPFE: true, Title: "T", Skills: []string{}}, nil
}

func TestExtractOfferHandler(t *testing.T) {
	f := &fakeExtract{}
	w := call(ExtractOffer(f), `{"text":"Stage PFE","company":"Novapay","today":"2026-11-24"}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Novapay", f.got.Company)
	assert.Contains(t, w.Body.String(), `"is_pfe":true`)
	for _, body := range []string{`{}`, `{bad`, `{"text":"t","today":"24/11/2026"}`, `{"text":"t","title":"` + strings.Repeat("x", 301) + `"}`} {
		assert.Equal(t, http.StatusBadRequest, call(ExtractOffer(f), body).Code, body)
	}
}

type fakeBook struct {
	services.AiService
	got api.ExtractBookRequest
}

func (f *fakeBook) ExtractBook(_ context.Context, r api.ExtractBookRequest) (*api.ExtractedBook, *models.ApiError) {
	f.got = r
	return &api.ExtractedBook{Company: "Novapay", Topics: []api.ExtractedTopic{{Title: "T", Skills: []string{}}}}, nil
}

func TestExtractBookHandler(t *testing.T) {
	f := &fakeBook{}
	w := call(ExtractBook(f), `{"company":"Novapay","today":"2026-11-24","pages":[{"page":3,"text":"Sujet NP-01"}]}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 3, f.got.Pages[0].Page)
	assert.Contains(t, w.Body.String(), `"topics":[{"ref":""`)
	for _, body := range []string{`{}`, `{bad`, `{"pages":[]}`, `{"pages":[{"page":0,"text":"t"}]}`, `{"pages":[{"page":501,"text":"t"}]}`,
		`{"pages":[{"page":1,"text":"t"}],"today":"24/11/2026"}`} {
		assert.Equal(t, http.StatusBadRequest, call(ExtractBook(f), body).Code, body)
	}
}

type fakeLogo struct {
	services.AiService
	gotLocate api.LocateLogoRequest
	gotCheck  api.CheckLogoRequest
}

func (f *fakeLogo) LocateLogo(_ context.Context, r api.LocateLogoRequest) (*api.LocateLogoResponse, *models.ApiError) {
	f.gotLocate = r
	if r.Company == "Ghost" {
		return &api.LocateLogoResponse{}, nil
	}
	return &api.LocateLogoResponse{Found: true, Box: []int{100, 50, 400, 150}}, nil
}

func (f *fakeLogo) CheckLogo(_ context.Context, r api.CheckLogoRequest) (*api.CheckLogoResponse, *models.ApiError) {
	f.gotCheck = r
	return &api.CheckLogoResponse{Match: true}, nil
}

func TestLogoHandlers(t *testing.T) {
	f := &fakeLogo{}
	img := `"image":{"media_type":"image/png","data":"AQID"}`
	w := call(LocateLogo(f), `{"company":"Novapay",`+img+`}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "Novapay", f.gotLocate.Company)
	assert.JSONEq(t, `{"found":true,"box":[100,50,400,150]}`, w.Body.String())
	w = call(LocateLogo(f), `{"company":"Ghost",`+img+`}`)
	assert.JSONEq(t, `{"found":false}`, w.Body.String(), "no box when not found")

	w = call(CheckLogo(f), `{"company":"Novapay","domain":"novapay.tn",`+img+`}`)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "novapay.tn", f.gotCheck.Domain)
	assert.JSONEq(t, `{"match":true}`, w.Body.String())

	for _, body := range []string{`{}`, `{bad`, `{` + img + `}`, `{"company":"Acme"}`, `{"company":"` + strings.Repeat("x", 201) + `",` + img + `}`,
		`{"company":"Acme","image":{"media_type":"image/gif","data":"R0lG"}}`, `{"company":"Acme","image":{"media_type":"image/png"}}`} {
		assert.Equal(t, http.StatusBadRequest, call(LocateLogo(f), body).Code, body)
		assert.Equal(t, http.StatusBadRequest, call(CheckLogo(f), body).Code, body)
	}
	assert.Equal(t, http.StatusBadRequest, call(CheckLogo(f), `{"company":"Acme","domain":"`+strings.Repeat("d", 254)+`",`+img+`}`).Code)
}
