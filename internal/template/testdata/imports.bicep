metadata name = 'imports-test'
metadata description = 'Template that exercises imported types and functions.'

import { tagsT, prefixName } from 'imports_types.bicep'
import * as shared from 'imports_types.bicep'

@description('A local type.')
type localT = {
  name: string
  tags: tagsT
  size: shared.sizeT
  sizes: shared.sizeT[]
}

@description('A local function.')
func localFn(value string) string => '${value}!'

@description('Resource tags.')
param tags tagsT = {}

@description('Size of the deployment.')
param size shared.sizeT = 'small'

@description('A local value.')
param local localT = {
  name: 'a'
  tags: {}
  size: 'small'
  sizes: []
}

@description('Shared settings.')
param settings shared.settingsT = {
  port: 80
}

output prefixed string = prefixName('a')
output suffixed string = shared.suffixName('b')
output localized string = localFn('c')
output sizeOut shared.sizeT = 'large'
