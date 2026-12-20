# pool-quota-view

CLIProxyAPI plugin that serves a pool-scoped Quota Management page from CPA itself.

Repository: https://github.com/parsa735/pool-quota-view

Pool users open the page, enter their own API key, and see Claude quota only for the accounts bound to that key. They do not receive the CPA management key.

This plugin does **not** register as a scheduler, so Key Account Bind keeps working.

## Page URL

```text
http://<cpa-host>:<port>/v0/resource/plugins/pool-quota-view/index
```

## Config

Copy the same bindings already used by `key-account-bind`:

```yaml
plugins:
  enabled: true
  dir: "plugins"
  configs:
    key-account-bind:
      enabled: true
      bindings:
        - "sk-frontend=claude-front-*.json"
        - "sk-content=claude-content-*.json"
    pool-quota-view:
      enabled: true
      refresh_min_interval_seconds: 30
      bindings:
        - "sk-frontend=claude-front-*.json"
        - "sk-content=claude-content-*.json"
```

## Build

Build on a machine with Go and gcc. Do not compile on a 512 MB CPA droplet.

```bash
make test
make build
```

The Linux amd64 plugin is `dist/pool-quota-view.so`.

Tagged releases publish store-compatible zips named `pool-quota-view_<version>_<goos>_<goarch>.zip` plus `checksums.txt`.

If the server is arm64:

```bash
make build-arm64
```

## Install from the CPA Plugin Store

After the plugin is listed in the official store:

1. Open the CPA management dashboard.
2. Open Plugin Store and install **Pool Quota View**.
3. Copy the same `key-account-bind` bindings into `plugins.configs.pool-quota-view`.
4. Restart CPA if the dashboard asks for it.

Pool users then open:

```text
http://<cpa-host>:<port>/v0/resource/plugins/pool-quota-view/index
```

## Install on the Docker CPA host

These steps match this deployment:

- container: `cli-proxy-api`
- config: `/home/ubuntu/CLIProxyAPI/config.yaml`
- plugins: `/home/ubuntu/CLIProxyAPI/plugins` → `/CLIProxyAPI/plugins`

1. On the CPA server, check architecture, home mode, port, and current plugins:

```bash
uname -m
docker exec cli-proxy-api uname -m
grep -n -E '^(port:|host:)|home:|plugins:|dir:|enabled:' /home/ubuntu/CLIProxyAPI/config.yaml | head
ls -la /home/ubuntu/CLIProxyAPI/plugins
```

If `uname -m` is `aarch64` or `arm64`, rebuild with `make build-arm64` before copying.

If `home.enabled` is true, resource pages return 404. Leave home mode off.

2. Copy the plugin from the build machine:

```bash
scp dist/pool-quota-view.so ubuntu@<server>:/home/ubuntu/CLIProxyAPI/plugins/pool-quota-view.so
```

3. Edit `/home/ubuntu/CLIProxyAPI/config.yaml`. Keep `plugins.enabled: true` and add `pool-quota-view` next to `key-account-bind`. Copy the same binding lines. Do not remove `key-account-bind`.

4. Restart CPA:

```bash
docker restart cli-proxy-api
docker logs --tail 80 cli-proxy-api
```

5. Confirm the plugin loaded:

```bash
docker exec cli-proxy-api ls -la /CLIProxyAPI/plugins
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:<port>/v0/resource/plugins/pool-quota-view/index
```

The index page should return `200`.

6. Open the page in a browser, enter one pool API key, and confirm only that pool's Claude accounts appear. Repeat with the other pool key.

7. Confirm a quota request without a header is rejected:

```bash
curl -i http://127.0.0.1:<port>/v0/resource/plugins/pool-quota-view/quota
```

## Rollback

```bash
rm /home/ubuntu/CLIProxyAPI/plugins/pool-quota-view.so
# remove the pool-quota-view block from config.yaml
docker restart cli-proxy-api
```
