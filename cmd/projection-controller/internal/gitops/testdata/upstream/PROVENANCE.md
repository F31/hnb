# Vendored upstream CRD schemas

These three files are **upstream artifacts**, not HNB code. They exist so the GitOps
handoff can be checked against the structural schema its consumer will actually
enforce, without a cluster and without a network call at test time.

| File | Upstream | Version | sha256 of the upstream file |
|---|---|---|---|
| `argoproj.io_application.v1alpha1.schema.yaml` | `argoproj/argo-cd` `manifests/crds/application-crd.yaml` | `v3.6.6` | `9fd0da3e7097ad6d1af614fabd5c960bc7ddb00d768c3ef485a2fda6e9460df8` |
| `helm.toolkit.fluxcd.io_helmrelease.v2.schema.yaml` | `fluxcd/helm-controller` `config/crd/bases/helm.toolkit.fluxcd.io_helmreleases.yaml` | `v1.7.3` | `6e2893d6de50837122a683d2b39de5db0f09f4a40176df3c206c66f2e1a68df1` |
| `source.toolkit.fluxcd.io_ocirepository.v1.schema.yaml` | `fluxcd/source-controller` `config/crd/bases/source.toolkit.fluxcd.io_ocirepositories.yaml` | `v1.10.3` | `dcb7198a1c747ad96b8ca5218d2780896800306098497159fa77ecd7aba9a886` |

Each file holds only `spec.versions[<served>].schema.openAPIV3Schema` from the CRD:
the conversion strategy, printer columns and scale subresource are not schema, and
the handoff objects are validated against the schema, not installed as CRDs.

The versions above are the **only** ones each upstream project served at those
tags, which is why the bundle hard-codes `argoproj.io/v1alpha1`,
`helm.toolkit.fluxcd.io/v2` and `source.toolkit.fluxcd.io/v1`. Older Flux releases
served `source.toolkit.fluxcd.io/v1beta2` only (source-controller `v1.4.1` serves
just `v1beta2`), so a Flux target older than source-controller `v1.5` cannot apply
this bundle as-is. That is a recorded limitation of the contract, not a template
bug.

## Regenerating

```sh
cd /tmp
curl -sSL -o app.yaml https://raw.githubusercontent.com/argoproj/argo-cd/v3.6.6/manifests/crds/application-crd.yaml
curl -sSL -o hr.yaml  https://raw.githubusercontent.com/fluxcd/helm-controller/v1.7.3/config/crd/bases/helm.toolkit.fluxcd.io_helmreleases.yaml
curl -sSL -o oci.yaml https://raw.githubusercontent.com/fluxcd/source-controller/v1.10.3/config/crd/bases/source.toolkit.fluxcd.io_ocirepositories.yaml
python3 - <<'PY'
import yaml, pathlib
pairs = [("app.yaml", "v1alpha1"), ("hr.yaml", "v2"), ("oci.yaml", "v1")]
for src, version in pairs:
    crd = [d for d in yaml.safe_load_all(pathlib.Path(src).read_bytes()) if d][0]
    schema = next(v["schema"]["openAPIV3Schema"] for v in crd["spec"]["versions"] if v["name"] == version)
    out = pathlib.Path("out") / (crd["spec"]["group"] + "_" + crd["spec"]["names"]["kind"].lower() + "." + version + ".schema.yaml")
    out.parent.mkdir(exist_ok=True)
    out.write_text(yaml.safe_dump(schema, sort_keys=False, width=100000), encoding="utf-8")
PY
sha256sum app.yaml hr.yaml oci.yaml
```

If the sha256 of an upstream file changes, the extraction must be repeated and the
table above updated — a schema that silently moved is exactly the kind of drift this
test exists to catch.
