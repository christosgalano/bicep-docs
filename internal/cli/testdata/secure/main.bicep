import { secretString as importedSecret } from 'types.bicep'

@secure()
type secretString = string

type creds = {
  user: string
  @secure()
  pw: string
}

param token secretString = 'DEFAULT-token-a1b2c3'
param account creds = {
  user: 'DEFAULT-user'
  pw: 'DEFAULT-pw-d4e5f6'
}
param tokens secretString[] = [
  'DEFAULT-list-g7h8i9'
]
param wrapper {
  inner: creds
} = {
  inner: {
    user: 'DEFAULT-wrapped-user'
    pw: 'DEFAULT-wrapped-pw-j0k1l2'
  }
}
param maybe secretString?
param imported importedSecret = 'DEFAULT-imported-p6q7r8'
@secure()
param plainSecure string = 'DEFAULT-plain-s9t0u1'
param name string = 'visible-default'

output echo string = name
