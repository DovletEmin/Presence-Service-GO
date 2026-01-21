package validator

import "testing"

func TestValidateUserID(t *testing.T) {
	tests := []struct {
		name    string
		userID  string
		wantErr bool
	}{
		{"valid alphanumeric", "user123", false},
		{"valid with dash", "user-123", false},
		{"valid with underscore", "user_123", false},
		{"empty string", "", true},
		{"too long", "a" + string(make([]byte, 65)), true},
		{"invalid characters", "user@123", true},
		{"spaces", "user 123", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUserID(tt.userID)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUserID() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateUserIDs(t *testing.T) {
	tests := []struct {
		name    string
		userIDs []string
		wantErr bool
	}{
		{"valid list", []string{"user1", "user2"}, false},
		{"empty list", []string{}, true},
		{"too many", make([]string, 101), true},
		{"invalid user in list", []string{"user1", "user@2"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Fill test data for "too many" case
			if len(tt.userIDs) == 101 {
				for i := range tt.userIDs {
					tt.userIDs[i] = "user"
				}
			}

			err := ValidateUserIDs(tt.userIDs)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUserIDs() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
