package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStudyJournalRecoversFromTailAndCheckpoint(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	now := studyTime(15, 12, 0)
	first := studyFixtureCard(t, l, "word000", 0).ID
	second := studyFixtureCard(t, l, "word001", 0).ID
	answerStudyCard(t, l, first, Good, now)

	journal := filepath.Join(dir, journalName)
	f, err := os.OpenFile(journal, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.WriteString(`{"revision":2,"review":`)
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	l = openStudyLibrary(t, dir)
	if got := l.Progress(nil, now).StudiedToday; got != 1 {
		t.Fatalf("studied count with a partial journal record = %d, want 1", got)
	}
	answerStudyCard(t, l, second, Good, now)
	l = openStudyLibrary(t, dir)
	if got := l.Progress(nil, now).StudiedToday; got != 2 {
		t.Fatalf("studied count after appending to the repaired journal = %d, want 2", got)
	}

	checkpointedRecords, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	// Simulate interruption after the snapshot was published but before cleanup.
	if err := os.WriteFile(journal, checkpointedRecords, 0o644); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	if got := l.Progress(nil, now).StudiedToday; got != 2 {
		t.Fatalf("studied count after reopening with checkpointed records = %d, want 2", got)
	}
	undoStudyCard(t, l, second, true)
	l = openStudyLibrary(t, dir)
	if got := l.Progress(nil, now).StudiedToday; got != 1 {
		t.Fatalf("studied count after reopening an undo = %d, want 1", got)
	}
	undoStudyCard(t, l, first, true)
}

func TestStudyMutationFailurePreservesState(t *testing.T) {
	dir := t.TempDir()
	l := importStudyFixture(t, dir)
	if err := l.Save(); err != nil {
		t.Fatal(err)
	}
	now := studyTime(15, 12, 0)
	deck := studyDeck(t, l, "英语::四级")
	card := studyFixtureCard(t, l, "word000", 0)
	original := l.Progress(&deck, now)

	journal := filepath.Join(dir, journalName)
	if err := os.Mkdir(journal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := l.Answer(card.ID, Good, now, 0); err == nil {
		t.Fatal("answer succeeded with a directory at the journal path")
	}
	if got := l.Progress(&deck, now); got != original {
		t.Fatalf("failed answer changed progress to %+v, want %+v", got, original)
	}
	undoStudyCard(t, l, 0, false)
	if err := os.Remove(journal); err != nil {
		t.Fatal(err)
	}
	answerStudyCard(t, l, card.ID, Good, now)
	answered := l.Progress(&deck, now)

	// A directory at the snapshot path forces the replacement to fail.
	snapshot := filepath.Join(dir, fileName)
	backup := filepath.Join(dir, "backup.json")
	if err := os.Rename(snapshot, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(snapshot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("new_per_day", "5"); err == nil || l.Setting("new_per_day") != "20" {
		t.Fatalf("failed setting write = %v, new_per_day = %q", err, l.Setting("new_per_day"))
	}
	if err := l.DeleteDeck(deck.ID); err == nil {
		t.Fatal("deck deletion succeeded with a directory at the snapshot path")
	}
	if got := l.Progress(&deck, now); got != answered {
		t.Fatalf("failed deletion changed progress to %+v, want %+v", got, answered)
	}
	if err := os.Remove(snapshot); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, snapshot); err != nil {
		t.Fatal(err)
	}
	l = openStudyLibrary(t, dir)
	undoStudyCard(t, l, card.ID, true)
	if got := l.Progress(&deck, now); got != original {
		t.Fatalf("progress after undo = %+v, want %+v", got, original)
	}
}
