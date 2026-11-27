package engine

import (
	"strings"
	"testing"
)

func TestApplyStorageClassIntentValidation(t *testing.T) {
	body := `{"apiVersion":"hnb.io/v1","kind":"ApplyStorageClass","metadata":{"idempotencyKey":"sc-apply","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c2","targetKind":"KubernetesTarget","expectedVersion":3,"storageClassName":"hnb-fast","storageProvisioner":"topolvm.io","storageReclaimPolicy":"Retain","storageVolumeBindingMode":"WaitForFirstConsumer","storageAllowVolumeExpansion":true,"storageClassParameters":{"fsType":"xfs"}}}`
	intent, err := ParseRuntimeIntent([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if intent.Kind != IntentApplyStorageClass || intent.Spec.TargetRef != intent.Spec.TargetID || intent.Spec.StorageAllowVolumeExpansion != true {
		t.Fatalf("intent = %+v", intent)
	}
	if action, ok := lifecycleAction(intent.Kind); !ok || action != "storage-class" {
		t.Fatalf("action = %q ok=%v", action, ok)
	}

	if _, err := ParseRuntimeIntent([]byte(strings.Replace(body, `"storageProvisioner":"topolvm.io",`, ``, 1))); err == nil {
		t.Fatal("missing provisioner was accepted")
	}
}

func TestDeleteStorageClassIntentRejectsApplyFields(t *testing.T) {
	body := `{"apiVersion":"hnb.io/v1","kind":"DeleteStorageClass","metadata":{"idempotencyKey":"sc-delete","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c2","targetKind":"KubernetesTarget","expectedVersion":3,"storageClassName":"hnb-fast","storageProvisioner":"topolvm.io"}}`
	if _, err := ParseRuntimeIntent([]byte(body)); err == nil {
		t.Fatal("delete with apply fields was accepted")
	}
}

func TestCreatePersistentVolumeClaimPlansClusterStep(t *testing.T) {
	body := `{"apiVersion":"hnb.io/v1","kind":"CreatePersistentVolumeClaim","metadata":{"idempotencyKey":"pvc-create","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c2","targetKind":"KubernetesTarget","expectedVersion":3,"storageClassName":"hnb-fast","storageClassUid":"sc-uid","parameters":{"namespace":"default","name":"data","accessMode":"ReadWriteOnce","requestedSize":"10Gi"}}}`
	intent, err := ParseRuntimeIntent([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if !IsClusterIntentKind(intent.Kind) {
		t.Fatalf("%s is not routed as a cluster intent", intent.Kind)
	}
	plan, err := NewPlanner(goldenLifecycleResolver{}).Plan(intent, "tenant-a", "", "", "", "actor-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || plan.Steps[0].StepType != "runtime_target.kubernetes.pvc-create" {
		t.Fatalf("steps = %+v", plan.Steps)
	}
}

func TestPersistentVolumeIntentsPlanClusterSteps(t *testing.T) {
	create := `{"apiVersion":"hnb.io/v1","kind":"CreatePersistentVolume","metadata":{"idempotencyKey":"pv-create","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c2","targetKind":"KubernetesTarget","expectedVersion":3,"resourceLabels":{"app":"db"},"parameters":{"action":"create","name":"pv-data","capacity":"10Gi","accessMode":"ReadWriteOnce","nfsServer":"nfs.example.test","nfsPath":"/exports/data"}}}`
	intent, err := ParseRuntimeIntent([]byte(create))
	if err != nil {
		t.Fatal(err)
	}
	if !IsClusterIntentKind(intent.Kind) {
		t.Fatalf("%s is not routed as a cluster intent", intent.Kind)
	}
	plan, err := NewPlanner(goldenLifecycleResolver{}).Plan(intent, "tenant-a", "", "", "", "actor-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || plan.Steps[0].StepType != "runtime_target.kubernetes.pv-create" {
		t.Fatalf("steps = %+v", plan.Steps)
	}
	if _, err := ParseRuntimeIntent([]byte(strings.Replace(create, `"/exports/data"`, `"../escape"`, 1))); err == nil {
		t.Fatal("parent traversal NFS path was accepted")
	}

	deleteBody := `{"apiVersion":"hnb.io/v1","kind":"DeletePersistentVolume","metadata":{"idempotencyKey":"pv-delete","correlationId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c1"},"spec":{"targetId":"018f6c2a-4a64-7b58-9cc3-9f70462f36c2","targetKind":"KubernetesTarget","expectedVersion":3,"parameters":{"action":"delete","name":"pv-data","expectedUID":"pv-uid","dataRetentionAcknowledged":"true"}}}`
	deleted, err := ParseRuntimeIntent([]byte(deleteBody))
	if err != nil {
		t.Fatal(err)
	}
	plan, err = NewPlanner(goldenLifecycleResolver{}).Plan(deleted, "tenant-a", "", "", "", "actor-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || plan.Steps[0].StepType != "runtime_target.kubernetes.pv-delete" {
		t.Fatalf("delete steps = %+v", plan.Steps)
	}
	if _, err := ParseRuntimeIntent([]byte(strings.Replace(deleteBody, `"dataRetentionAcknowledged":"true"`, `"dataRetentionAcknowledged":"false"`, 1))); err == nil {
		t.Fatal("PV delete without data retention acknowledgement was accepted")
	}
}
