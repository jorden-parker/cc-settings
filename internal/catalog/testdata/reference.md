> ## Documentation Index
> Fetch the complete documentation index somewhere.

# All settings

> Reference summary line.

## Settings index

Every key below links to its entry.

| Key | Description | Topic | Scope |
| :- | :- | :- | :- |
| [`alphaEnabled`](#alphaenabled) | Turn [alpha](https://example.com/alpha.md) off or on | Model and responses | Any file |
| [`betaLevel`](#betalevel) | Pick the `beta` level | Model and responses | Any file |
| [`gammaPaths`](#gammapaths) | List paths for gamma | Memory and context | User, local, or managed |
| [`delta`](#delta) | Configure delta | Memory and context | Any file |
| [`delta.limit`](#delta-limit) | Cap delta | Memory and context | User or managed |
| [`delta.mode`](#delta-mode) | Choose how delta runs | Memory and context | Any file |
| [`epsilonRules`](#epsilonrules) | Deploy epsilon rules | Enterprise and managed settings | Managed |
| [`zetaTheme`](#zetatheme) | Pick the zeta theme | Global config settings | Global config |
| [`etaCommand`](#etacommand) | Run your own eta command | Memory and context | Any file |
| [`lambdaLocks`](#lambdalocks) | Lock lambda surfaces | Enterprise and managed settings | Managed |
| [`lambdaLocks.one`](#lambdalocks-one) | Lock surface one | Enterprise and managed settings | Managed |
| [`muLegacy`](#mulegacy) | Removed in v2.1.277, together with the tool it sized | Memory and context | Any file |
| [`nuCap`](#nucap) | Cap nu | Model and responses | Any file |

## Model and responses

Intro paragraph for the topic.

### `alphaEnabled`

Turn [alpha](https://example.com/alpha.md) off for every session by setting this to `false`. Alpha is on by default.

A second paragraph with **bold** text.

> [!NOTE]
>
> A note that should not be part of the description.

* **Scope**: [`Any file`](#scopes)
* **Type**: Boolean
  * `true`: alpha stays on
  * `false`: alpha is turned off
* **Default**: unset, so alpha is on
* **Per-session overrides**: `--alpha` wins for one session

```json settings.json theme={null}
{
  "alphaEnabled": false
}
```

Trailing prose after the example.

### `betaLevel`

Set the beta level.

* **Scope**: [`Any file`](#scopes)
* **Type**: string, one of:
  * `"low"`: the least beta
  * `"high"`: the most beta, see [details](https://example.com/beta.md)
* **Default**: `"low"`

```json settings.json theme={null}
{
  "betaLevel": "high"
}
```

### `nuCap`

Cap nu.

* **Scope**: [`Any file`](#scopes)
* **Type**: string, one of `"low"`, `"high"`, or `"max"`. A `"max"` value sets no cap
* **Default**: unset

## Memory and context

### `gammaPaths`

List the paths gamma reads.

* **Scope**: [`User, local, or managed`](#scopes)
* **Type**: array of path strings
* **Default**: unset

```json settings.json theme={null}
{
  "gammaPaths": ["~/one", "./two"]
}
```

### `delta`

Configure delta with its sub-keys.

* **Scope**: [`Any file`](#scopes)
* **Type**: object with `limit` and `mode`
* **Default**: unset

```json settings.json theme={null}
{
  "delta": {
    "limit": 5,
    "mode": "eager"
  }
}
```

#### Fields for `delta`

Extra heading that is not a key.

### `delta.limit`

Cap how many deltas run.

* **Scope**: [`User or managed`](#scopes)
* **Type**: number of deltas, a positive integer
* **Default**: `3`

```json settings.json theme={null}
{
  "delta": {
    "limit": 5
  }
}
```

### `delta.mode`

Choose how delta runs.

* **Scope**: [`Any file`](#scopes)
* **Type**: string, one of `"eager"`, `"lazy"`, or `"off"`
* **Default**: `"lazy"`

### `etaCommand`

Run your own command.

* **Scope**: [`Any file`](#scopes)
* **Type**: string, a shell command such as `"echo hi"`
* **Default**: unset

### `muLegacy`

> [!WARNING]
>
> Removed in v2.1.277. Setting it has no effect.

Through v2.1.276, you set this key to a number.

## Enterprise and managed settings

### `lambdaLocks`

Lock surfaces.

* **Scope**: [`Managed`](#scopes)
* **Type**: `true` to lock all of them, or an array naming the ones to lock, from `"one"` and `"two"`
* **Default**: unset

```json managed-settings.json theme={null}
{
  "lambdaLocks": ["one", "two"]
}
```

### `lambdaLocks.one`

Lock surface one.

* **Scope**: [`Managed`](#scopes)
* **Type**: the string `"one"` in the [`lambdaLocks`](#lambdalocks) array
* **Default**: not locked

```json managed-settings.json theme={null}
{
  "lambdaLocks": ["one"]
}
```

### `epsilonRules`

Deploy rules for epsilon.

* **Scope**: [`Managed`](#scopes). Ignored elsewhere
* **Type**: array of objects, each with a `name`
* **Default**: unset

```json managed-settings.json theme={null}
{
  "epsilonRules": [{ "name": "one" }]
}
```

## Global config settings

### `zetaTheme`

Pick the theme.

* **Scope**: [`Global config`](#scopes)
* **Type**: string, any theme name
* **Default**: `"dark"`

## See also

* Other pages
