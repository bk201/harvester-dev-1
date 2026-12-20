# Golden images

Suppose you deploy a cluster, and you want a way to test it repeatedly. You can use the golden image feature to save the VM disks and restore them later. Thus you don't need to re-install from ISO again.

## Create a cluster

First create a cluster as usual: edit `config.yaml` and `task up`.

## Save the cluster to a golden image

```bash
task op:nodes-golden-create -- VERSION

# for example: task op:nodes-golden-create -- v1.8.1
```

**VERSION** is the name of the golden image set. You must provide it.

The script also writes `meta.yaml` into the golden version directory. It records `node_count` and these attributes of each enabled node: `ip`, `disks`, `interfaces`, and `mgmt_interface`. It also records `registry_mirrors`, copied from `.harvester.registry_mirrors` in `config.yaml`.

`meta.yaml` records the mirrors in `config.yaml`, not the mirrors that the cluster uses. If you set `.harvester.registry_mirrors`, run [`task op:harvester-configure-registries`](../harvester/configure-registries.md) before `task op:nodes-golden-create`.

Optionally, pass `--timestamp TS` to record an arbitrary timestamp in the golden image metadata (the `timestamp` field of `meta.yaml`). This is used to track the source artifact's freshness, e.g. by [`golden-prepare.sh`](../../scripts/golden-prepare.sh):

```bash
task op:nodes-golden-create -- --timestamp TS VERSION
```

`golden-prepare.sh` runs `op:harvester-configure-registries` after `task up` and before it creates the golden image. A restored cluster then already runs RKE2 with the mirrors. The script rebuilds the golden image when `.harvester.registry_mirrors` in `config.yaml` differs from `registry_mirrors` in `meta.yaml`. A `meta.yaml` without `registry_mirrors` counts as no mirrors.

> [!NOTE]
> Golden images are stored under `<base_dir>/<repo_id>/<version>`:
> - `base_dir` defaults to `/var/lib/libvirt/images/golden`. Override it with `.golden.base_dir` in `config.yaml`.
> - `repo_id` isolates golden images per cluster and defaults to `.provider.domain_prefix`. Override it with `.golden.repo_id` in `config.yaml`.
> - You must ensure the user you are using has permission to create folders and files under the golden base directory. A quick guide is to add the current user to the group which generally owns libvirt images (for example, the `libvirt` group), and change the directory mode of `/var/lib/libvirt/images` with `chmod u=rwx,g=rwxs,o=rx /var/lib/libvirt/images`.


## Restore

Run the following command to restore a golden image. The cluster will be booted up and the script waits for it to be ready.

```bash
task op:nodes-destroy
task op:nodes-golden-restore-and-boot -- VERSION
```

Before touching any disk, the restore checks `config.yaml` against the golden metadata:

- `node_count` doesn't need to match. If it differs, it is set in `config.yaml` to the value from the golden image.
- For each node in the golden image, `ip`, `disks`, `interfaces`, and `mgmt_interface` must match the same entry in `.nodes` of `config.yaml`. If any of them differ, the restore stops and shows the differences.

## Prepare and restore a release golden image

`task golden-release-up` makes sure a golden image of a Harvester release (from a release server such as https://releases.rancher.com/harvester) exists, and then restores the cluster from it. CI workflows can call this one task instead of running the steps below themselves.

```bash
task golden-release-up -- [--release-server URL] [--release-prefix NAME] \
  [--proxy|--proxy-insecure] [--node-count N] [--name NAME] \
  [--result-file PATH] VERSION

# for example: a 1-node golden image of v1.9.1, fetched through the artifact server proxy
task golden-release-up -- --proxy --node-count 1 v1.9.1
```

- `VERSION` is a release version such as `v1.9.1` or `v1.9.1-rc1`.
- `--release-server`, `--release-prefix`, `--proxy` and `--proxy-insecure` are passed to [`task select-install-remote-iso`](../artifact-server.md). The release server and prefix default to `.harvester_release_url` and `.harvester_release_prefix` in `config.yaml`.
- `--node-count` is the node count of a new golden image. It defaults to `.node_count` in `config.yaml`.
- `--name` is the golden image name. It defaults to `[PREFIX-]VERSION-Nn`, without the prefix when it is `harvester`: for example `v1.9.1-3n` or `suse-virtualization-v1.9.1-1n`.

The script is [`golden-release-prepare.sh`](../../scripts/golden-release-prepare.sh). If the golden image doesn't exist, it creates the image:

1. `task select-install-remote-iso` with the release options.
1. `task clean -- --force`, `task node-count -- N`, and `task up`.
1. `task op:harvester-configure-registries`, if `.harvester.registry_mirrors` is set.
1. `task op:nodes-golden-create -- NAME`.

Then it always restores the cluster from the golden image, also right after it creates one:

1. `task select-install-remote-iso` with the same options.
1. `task node-count` with `node_count` from the golden `meta.yaml`.
1. `task clean -- --force` and `task admin-up`. This rebuilds the infra without installing Harvester. It also recreates the Rancher VM when `rancher.enabled` is true.
1. `task op:nodes-destroy` and `task op:nodes-golden-restore-and-boot -- NAME`.

A release ISO doesn't change, so an existing golden image is reused as is. `--node-count` only applies when the image is created; a restore uses the node count in `meta.yaml`. The script doesn't rebuild the image when the registry mirrors in `config.yaml` differ from the ones in `meta.yaml`; it prints a warning. To rebuild an image, remove it with `task op:nodes-golden-clean -- --force NAME` first.

If the golden directory exists but has no `meta.yaml`, for example after an interrupted create, the script stops and asks you to remove it with `task op:nodes-golden-clean -- --force NAME`.

With `--result-file PATH`, the script writes these lines to `PATH` when it finishes, e.g. to append to `$GITHUB_OUTPUT`:

```
name=v1.9.1-1n
version=v1.9.1
node_count=1
created=true
```

`created` is `true` if the script created the golden image in this run.

> [!WARNING]
> Like `task clean`, the task destroys the current cluster and infra without asking.

## List and inspect golden images

```bash
# list all golden images for this repo_id
task op:nodes-golden-list

# show the metadata and disk files of one version
task op:nodes-golden-info -- VERSION
```

## Clean a golden image

```bash
task op:nodes-golden-clean -- VERSION

# omit VERSION to remove all golden images for this repo_id
task op:nodes-golden-clean
```

The task asks for confirmation before removing anything. Pass `--force`
to skip the prompt, e.g. in scripts:

```bash
task op:nodes-golden-clean -- --force VERSION
```


