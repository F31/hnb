package main

import (
	"testing"

	"github.com/F31/hnb/pkg/appstore"
)

func TestBuildApplicationInstallPlan(t *testing.T) {
	release := &appstore.Release{ID: "r1", Status: appstore.RelPublished}
	plan, err := buildApplicationPlan("install", release, nil, nil)
	if err != nil || plan.Status != "ready" || len(plan.Steps) != 5 || len(plan.Warnings) != 1 {
		t.Fatalf("plan = %+v err=%v", plan, err)
	}
	if plan.Steps[1].ID != "pull" || plan.Checks[0].ID != "release-published" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestBuildApplicationUpgradePlanInSyncAndBlocked(t *testing.T) {
	release := &appstore.Release{ID: "r2", Status: appstore.RelPublished}
	same := &appstore.Application{ID: "a1", ReleaseID: "r2", Status: appstore.AppReady}
	plan, err := buildApplicationPlan("upgrade", release, same, nil)
	if err != nil || plan.Status != "in-sync" {
		t.Fatalf("same = %+v err=%v", plan, err)
	}
	draft := &appstore.Release{ID: "r3", Status: appstore.RelDraft}
	blocked, err := buildApplicationPlan("upgrade", draft, &appstore.Application{ID: "a1", ReleaseID: "r2", Status: appstore.AppReady}, nil)
	if err != nil || blocked.Status != "blocked" {
		t.Fatalf("draft = %+v err=%v", blocked, err)
	}
}

func TestBuildApplicationPlanRejectsInvalidArtifactAndUninstall(t *testing.T) {
	release := &appstore.Release{ID: "r1", Status: appstore.RelPublished}
	blocked, err := buildApplicationPlan("install", release, nil, []appstore.Artifact{{
		Name: "bad", ArtifactType: appstore.ArtContainer, Repository: "hnb/apps", Digest: "sha256:ABC",
		VerificationStatus: appstore.ArtifactVerified, LifecycleState: appstore.ArtifactActive,
	}})
	if err != nil || blocked.Status != "blocked" {
		t.Fatalf("blocked = %+v err=%v", blocked, err)
	}
	uninstall, err := buildApplicationPlan("uninstall", nil, &appstore.Application{ID: "a1", ReleaseID: "r1", Status: appstore.AppReady}, nil)
	if err != nil || uninstall.Status != "ready" || len(uninstall.Steps) != 4 {
		t.Fatalf("uninstall = %+v err=%v", uninstall, err)
	}
}
