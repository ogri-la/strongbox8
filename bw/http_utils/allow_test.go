package http_utils

import "net/url"

// allows every URL. tests use it with servers on `127.0.0.1`, which no policy allows.
func allow_any(*url.URL) error {
	return nil
}
