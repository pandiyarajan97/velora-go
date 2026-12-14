package Requests

import vhttp "velora-go/framework/http"

// StorePostRequest validates and authorizes creating a post.
func StorePostRequest() vhttp.FormRequest {
	return vhttp.FormRequest{
		Authorize: func(req *vhttp.Request) bool {
			return req.User() != nil
		},
		Rules: func(_ *vhttp.Request) map[string]string {
			return map[string]string{
				"title":     "required|string|min:3|max:150",
				"body":      "required|string|min:10",
				"published": "sometimes|boolean",
			}
		},
	}
}
