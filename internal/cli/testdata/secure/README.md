# testdata/secure/main.bicep

## Parameters

| Name | Status | Type | Description | Default |
| --- | --- | --- | --- | --- |
| account | Optional | creds (uddt) |  | (secure) |
| imported | Optional | importedSecret (uddt) |  | (secure) |
| maybe | Optional | secretString (uddt) |  | null |
| name | Optional | string |  | "visible-default" |
| plainSecure | Optional | string (secure) |  | (secure) |
| token | Optional | secretString (uddt) |  | (secure) |
| tokens | Optional | secretString[] (uddt) |  | (secure) |
| wrapper | Optional | object |  | (secure) |
