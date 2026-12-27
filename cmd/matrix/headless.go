//go:build vivahead

// Command matrix, headless build: importing headless/auto makes RunCanvas serve
// the headless line protocol instead of opening a window when the process starts
// with VIVA_HEADLESS set. Release builds (without the tag) never include it.
package main

import _ "github.com/vivaui/viva/headless/auto"
