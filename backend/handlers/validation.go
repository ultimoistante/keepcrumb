package handlers

import (
	"errors"
	"regexp"
	"unicode/utf8"
)

const (
	maxTitleRunes   = 500
	maxTagNameRunes = 64
	maxEmojiBytes   = 32
)

// noteColorRe allows the named palette of the interface, plus plain hex
// colours. Anything else could inject CSS into the card's style attribute.
var noteColorRe = regexp.MustCompile(`^(|red|orange|yellow|green|teal|cyan|blue|purple|pink|brown|grey|#[0-9a-fA-F]{3}|#[0-9a-fA-F]{6})$`)

// noteBackgroundRe lists the patterns shipped with the interface: the value
// ends up in an image address.
var noteBackgroundRe = regexp.MustCompile(`^(|lines|grid|dots|waves|hills|mountains|leaves|crumbs)$`)

func validateNoteTitle(title string) error {
	if utf8.RuneCountInString(title) > maxTitleRunes {
		return errors.New("title must be at most 500 characters")
	}
	return nil
}

func validateNoteColor(color string) error {
	if !noteColorRe.MatchString(color) {
		return errors.New("invalid color")
	}
	return nil
}

func validateNoteBackground(background string) error {
	if !noteBackgroundRe.MatchString(background) {
		return errors.New("invalid background")
	}
	return nil
}

func validateTag(name, emoji string) error {
	if utf8.RuneCountInString(name) > maxTagNameRunes {
		return errors.New("tag name must be at most 64 characters")
	}
	if len(emoji) > maxEmojiBytes {
		return errors.New("emoji too long")
	}
	return nil
}
