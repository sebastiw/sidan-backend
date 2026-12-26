package router

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sebastiw/sidan-backend/src/models"
)

// FilterEntryMessage applies permission-based message filtering and sets Entry.Liked
// Logic matches stored procedure ReadEntries:
// - No permissions (public) → show full message
// - user_id=0 (secret to everyone) → show full message
// - Has specific user_ids and (requester in list OR requester is author) → show message with prefix
// - Has specific user_ids and requester NOT in list → show only "hemlis" and clear all other fields
func FilterEntryMessage(entry *models.Entry, viewerMemberID *int64) {
	// Per-viewer flag; redactEntry clears it again for entries the viewer can't read
	setLiked(entry, viewerMemberID)

	// No permissions = public entry, show full message
	if len(entry.Permissions) == 0 {
		return
	}

	// Check if secret to everyone (user_id=0)
	isSecretToEveryone := false
	permittedUserIDs := []int64{}

	for _, perm := range entry.Permissions {
		if perm.UserId == 0 {
			isSecretToEveryone = true
		} else {
			permittedUserIDs = append(permittedUserIDs, perm.UserId)
		}
	}

	// Secret to everyone (user_id=0) → visible to all authenticated members, hidden from unauthenticated
	if isSecretToEveryone {
		if viewerMemberID == nil {
			redactEntry(entry)
		}
		return
	}

	// Personal secret - check if viewer has permission
	// No viewer (unauthenticated) → show "hemlis" and clear all fields
	if viewerMemberID == nil {
		redactEntry(entry)
		return
	}

	// Check if viewer is the author (extract member number from sig like "#8")
	authorMemberID := extractMemberIDFromSig(entry.Sig)
	isAuthor := authorMemberID != nil && *authorMemberID == *viewerMemberID

	// Check if viewer is in permitted list
	isPermitted := false
	for _, permUserID := range permittedUserIDs {
		if permUserID == *viewerMemberID {
			isPermitted = true
			break
		}
	}

	// Viewer is author OR in permitted list → show message with prefix
	if isAuthor || isPermitted {
		// Build "hemlis Till #1,#2,#3" prefix
		userIDStrings := make([]string, len(permittedUserIDs))
		for i, uid := range permittedUserIDs {
			userIDStrings[i] = fmt.Sprintf("#%d", uid)
		}
		prefix := fmt.Sprintf("<small>hemlis Till %s:</small><br>", strings.Join(userIDStrings, ","))
		entry.Msg = prefix + entry.Msg
		return
	}

	// Viewer NOT authorized → show only "hemlis" and clear all fields
	redactEntry(entry)
}

// redactEntry clears all sensitive fields from an entry, leaving only "hemlis"
// Clears: msg (→ "hemlis"), sig, email, place, ip, host, lat, lon, sidekicks, likes
func redactEntry(entry *models.Entry) {
	entry.Msg = "hemlis"
	entry.Sig = ""
	entry.Email = ""
	entry.Place = ""
	entry.Ip = nil
	entry.Host = nil
	entry.Lat = nil
	entry.Lon = nil
	entry.Olsug = nil
	entry.Enheter = 0
	entry.SideKicks = nil
	entry.Likes = 0
	entry.Liked = false
}

// FilterEntriesMessages applies FilterEntryMessage to a slice of entries
func FilterEntriesMessages(entries []models.Entry, viewerMemberID *int64) {
	for i := range entries {
		FilterEntryMessage(&entries[i], viewerMemberID)
	}
}

// extractMemberIDFromSig extracts the member number from a member signature like "#123".
// Only "#N" is a member: "P456" (prospect) and "S789" (suspect) are other people whose
// numbers get reused, so they must not be mistaken for member 456 or 789.
// Returns nil if the signature isn't a member signature.
func extractMemberIDFromSig(sig string) *int64 {
	if len(sig) < 2 || sig[0] != '#' {
		return nil
	}
	if num, err := strconv.ParseInt(sig[1:], 10, 64); err == nil {
		return &num
	}
	return nil
}

// setLiked sets entry.Liked if the viewer (nil if unauthenticated) has liked it.
// Likes by members are stored with the member number as sig (see likeEntryHandler).
func setLiked(entry *models.Entry, viewerMemberID *int64) {
	entry.Liked = false
	if viewerMemberID == nil {
		return
	}
	sig := strconv.FormatInt(*viewerMemberID, 10)
	for _, like := range entry.LikeRecords {
		if like.Sig == sig {
			entry.Liked = true
			return
		}
	}
}
