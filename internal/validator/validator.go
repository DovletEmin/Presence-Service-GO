package validator

import (
	"errors"
	"regexp"
)

var (
	// ErrInvalidUserID indicates an invalid user ID format
	ErrInvalidUserID = errors.New("invalid user ID format")

	// ErrInvalidChannelID indicates an invalid channel ID format
	ErrInvalidChannelID = errors.New("invalid channel ID format")

	// ErrEmptyField indicates a required field is empty
	ErrEmptyField = errors.New("required field is empty")
)

var (
	// userIDRegex validates user ID format (alphanumeric, dash, underscore)
	userIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

	// channelIDRegex validates channel ID format
	channelIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
)

// ValidateUserID validates a user ID
func ValidateUserID(userID string) error {
	if userID == "" {
		return ErrEmptyField
	}

	if !userIDRegex.MatchString(userID) {
		return ErrInvalidUserID
	}

	return nil
}

// ValidateChannelID validates a channel ID
func ValidateChannelID(channelID string) error {
	if channelID == "" {
		return ErrEmptyField
	}

	if !channelIDRegex.MatchString(channelID) {
		return ErrInvalidChannelID
	}

	return nil
}

// ValidateUserIDs validates multiple user IDs
func ValidateUserIDs(userIDs []string) error {
	if len(userIDs) == 0 {
		return ErrEmptyField
	}

	if len(userIDs) > 100 {
		return errors.New("too many user IDs (max 100)")
	}

	for _, userID := range userIDs {
		if err := ValidateUserID(userID); err != nil {
			return err
		}
	}

	return nil
}
