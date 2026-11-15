package handler

import "testing"

func TestApplicationDeliveryStepsDeployWithServiceAndRoute(t *testing.T) {
	req := applicationActionRequest{
		Action: "deploy", Hostname: "app.hnb.test", GatewayName: "hnb-lab",
		GatewayNamespace: "hnb-gateway", GatewaySection: "web", ServicePort: "8080",
	}
	binding := applicationDeliveryBinding{
		Namespace: "hnb-app", WorkloadName: "demo", ServiceName: "demo-svc", IngressName: "demo-route",
		TargetID: "47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc",
	}
	steps := applicationDeliverySteps(req, binding, map[string]string{"image": "nginx"})
	if len(steps) != 3 {
		t.Fatalf("steps = %#v", steps)
	}
	for _, step := range steps {
		targetID := step["inputs"].(map[string]string)["target_id"]
		if targetID != binding.TargetID {
			t.Fatalf("step %s target_id = %q", step["id"], targetID)
		}
	}
	if steps[0]["stepType"] != "deploy" || steps[1]["stepType"] != "service.deploy" || steps[2]["stepType"] != "httproute.deploy" {
		t.Fatalf("step types = %#v", steps)
	}
	if got := steps[1]["dependsOn"].([]string); len(got) != 1 || got[0] != "application-deploy" {
		t.Fatalf("service dependsOn = %#v", got)
	}
	if got := steps[2]["dependsOn"].([]string); len(got) != 1 || got[0] != "application-service-deploy" {
		t.Fatalf("httproute dependsOn = %#v", got)
	}
	routeInputs := steps[2]["inputs"].(map[string]string)
	if routeInputs["namespace"] != "hnb-app" || routeInputs["hostname"] != "app.hnb.test" ||
		routeInputs["gateway_name"] != "hnb-lab" || routeInputs["gateway_namespace"] != "hnb-gateway" ||
		routeInputs["gateway_section_name"] != "web" || routeInputs["service_name"] != "demo-svc" ||
		routeInputs["service_port"] != "8080" {
		t.Fatalf("route inputs = %#v", routeInputs)
	}
}

func TestApplicationDeliveryStepsDeployWithoutRoute(t *testing.T) {
	req := applicationActionRequest{Action: "deploy"}
	binding := applicationDeliveryBinding{
		Namespace: "hnb-app", WorkloadName: "demo", ServiceName: "demo-svc",
	}
	steps := applicationDeliverySteps(req, binding, map[string]string{"image": "nginx"})
	if len(steps) != 2 {
		t.Fatalf("steps = %#v", steps)
	}
	serviceInputs := steps[1]["inputs"].(map[string]string)
	if serviceInputs["port"] != "80" {
		t.Fatalf("default port = %#v", serviceInputs)
	}
}

func TestApplicationDeliveryStepsDeployWithoutService(t *testing.T) {
	steps := applicationDeliverySteps(applicationActionRequest{Action: "deploy"}, applicationDeliveryBinding{Namespace: "hnb-app", WorkloadName: "demo"}, map[string]string{"image": "nginx"})
	if len(steps) != 1 || steps[0]["stepType"] != "deploy" {
		t.Fatalf("steps = %#v", steps)
	}
}

func TestApplicationDeliveryStepsDeleteRemovesServiceAndRoute(t *testing.T) {
	binding := applicationDeliveryBinding{
		Namespace: "hnb-app", WorkloadName: "demo", ServiceName: "demo-svc", IngressName: "demo-route",
	}
	steps := applicationDeliverySteps(applicationActionRequest{Action: "delete"}, binding, map[string]string{"expected_uid": "uid"})
	if len(steps) != 3 {
		t.Fatalf("steps = %#v", steps)
	}
	if steps[0]["stepType"] != "delete" || steps[1]["stepType"] != "service.delete" || steps[2]["stepType"] != "httproute.delete" {
		t.Fatalf("step types = %#v", steps)
	}
}

func TestApplicationDeliveryStepsUpgradeLeavesServiceAndRoute(t *testing.T) {
	binding := applicationDeliveryBinding{
		Namespace: "hnb-app", WorkloadName: "demo", ServiceName: "demo-svc", IngressName: "demo-route",
	}
	steps := applicationDeliverySteps(applicationActionRequest{Action: "upgrade"}, binding, map[string]string{"source_image": "a", "target_image": "b"})
	if len(steps) != 1 || steps[0]["stepType"] != "workload.upgrade" {
		t.Fatalf("steps = %#v", steps)
	}
}
