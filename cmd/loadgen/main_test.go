package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortID(t *testing.T) {
	for _, shortURL := range []string{
		"http://localhost:8080/abc12345",
		"https://short.example/abc12345",
		"https://short.example/prefix/abc12345",
	} {
		id, err := shortID(shortURL)
		require.NoError(t, err)
		assert.Equal(t, "abc12345", id)
	}
}

func TestShortID_Invalid(t *testing.T) {
	for _, shortURL := range []string{"", "http://localhost:8080", "http://localhost:8080/", "http://localhost:bad/abc"} {
		_, err := shortID(shortURL)
		assert.Error(t, err, shortURL)
	}
}
