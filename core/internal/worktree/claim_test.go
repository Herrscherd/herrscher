package worktree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

func TestDeleteWorktreeRefusesAPathClaimedForASessionBeingCreated(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "free")
	claim, err := shop.inventory().checkouts.Claim(path)
	if err != nil {
		t.Fatal(err)
	}
	defer claim.Release()

	for _, force := range []bool{false, true} {
		err := shop.inventory().DeleteWorktree(t.Context(), path, force)
		requireRefusal(t, err, RefusedReserved, path)
		requireKept(t, path)
	}
}

func TestDeleteWorktreeTakesTheClaimItsCheckRunsUnder(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.addFreeWorktree(t, "free")
	if err := shop.inventory().DeleteWorktree(t.Context(), path, false); err != nil {
		t.Fatal(err)
	}
	claim, err := shop.inventory().checkouts.Claim(path)
	if err != nil {
		t.Fatalf("the claim of a deleted worktree stayed taken: %v", err)
	}
	claim.Release()
}

func TestAPathClaimedByADeletionCannotBeCreatedOver(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.sessionPath("fresh")
	deletion, err := shop.inventory().checkouts.Claim(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shop.inventory().checkouts.Claim(path); !errors.Is(err, ErrClaimed) {
		t.Fatalf("second claim = %v, want %v", err, ErrClaimed)
	}
	deletion.Release()
	if _, err := shop.inventory().checkouts.Claim(path); err != nil {
		t.Fatalf("claim after release: %v", err)
	}
}

func TestAWorktreeCheckedOutUnderItsClaimIsRefusedUntilTheClaimIsReleased(t *testing.T) {
	shop := newProjectWorkshop(t)
	claim, err := shop.inventory().checkouts.Claim(shop.sessionPath("feat"))
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := shop.inventory().checkouts.Checkout(t.Context(), shop.repo, "feat", "")
	if err != nil {
		t.Fatal(err)
	}
	requireRefusal(t, shop.inventory().DeleteWorktree(t.Context(), checkout.Path, true), RefusedReserved, checkout.Path)
	requireKept(t, checkout.Path)
	claim.Release()
	if err := shop.inventory().DeleteWorktree(t.Context(), checkout.Path, false); err != nil {
		t.Fatalf("delete once the creation released its claim: %v", err)
	}
}

func TestAClaimLeftByADeadProcessIsTakenOver(t *testing.T) {
	shop := newProjectWorkshop(t)
	path := shop.sessionPath("orphan")
	dir := filepath.Join(shop.repo, sessionsDir, claimsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	key, err := canonicalPathForComparison(path)
	if err != nil {
		t.Fatal(err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, claimKey(key)), []byte(strconv.Itoa(deadPID(t))), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	claim, err := shop.inventory().checkouts.Claim(path)
	if err != nil {
		t.Fatalf("claim over a dead process: %v", err)
	}
	claim.Release()
}

func TestAPathOutsideASessionsRootGetsNoClaimAndNoFolder(t *testing.T) {
	shop := newProjectWorkshop(t)
	outside := filepath.Join(t.TempDir(), "scratch", "notes")
	claim, err := shop.inventory().checkouts.Claim(outside)
	if err != nil {
		t.Fatal(err)
	}
	claim.Release()
	if _, err := os.Stat(filepath.Join(filepath.Dir(outside), claimsDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a claim outside a sessions root created a folder: %v", err)
	}
}

func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}
