package api

// LocateLogoRequest is the body of POST /ai/logos/locate: the first page of a company's PFE book, as a picture.
type LocateLogoRequest struct {
	Company string      `json:"company" binding:"required,min=1,max=200"`
	Image   *ParseImage `json:"image" binding:"required"`
}

// LocateLogoResponse says whether the company's logo shows on the page and, when it does, the tightest box around it
// as [x0, y0, x1, y1], each 0 to 1000 relative to the page width and height.
type LocateLogoResponse struct {
	Found bool  `json:"found"`
	Box   []int `json:"box,omitempty"`
}

// CheckLogoRequest is the body of POST /ai/logos/check: an image that may be the company's logo; the domain is a hint.
type CheckLogoRequest struct {
	Company string      `json:"company" binding:"required,min=1,max=200"`
	Domain  string      `json:"domain" binding:"max=253"`
	Image   *ParseImage `json:"image" binding:"required"`
}

// CheckLogoResponse is true only when the image is clearly the company's logo or brand mark.
type CheckLogoResponse struct {
	Match bool `json:"match"`
}
