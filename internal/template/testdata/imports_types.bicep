@export()
@description('Shared tag type.')
type tagsT = { *: string }

@export()
@description('Shared size type.')
type sizeT = 'small' | 'large'

@export()
@description('Shared settings type.')
type settingsT = {
  @description('The port.')
  port: int
}

@export()
@description('Prefixes a name.')
func prefixName(name string) string => 'x-${name}'

@export()
@description('Suffixes a name.')
func suffixName(name string) string => '${name}-x'
