package main

import (
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

func basicAuth(user, token string) *githttp.BasicAuth {
	return &githttp.BasicAuth{Username: user, Password: token}
}
