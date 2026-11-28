metadata name = 'Usage fixture'

param rName string
param rCount int

param pQuote string = 'it\'s'
param pLocation string = resourceGroup().location
param pFormat string = '${pQuote}-x'
param pUnique string = uniqueString(resourceGroup().id)
param pConcat string = concat('a', 'b')
param pTernary string = empty(pQuote) ? 'a' : 'b'
param pAdd string = string(length(pQuote) + 1)
param pNot string = string(!empty(pQuote))
param pAnd string = string(!empty(pQuote) && true)
param pEquals string = string(pQuote == 'x')
param pCoalesce string = pQuote ?? 'x'
param pFmtQuote string = '${pQuote}it\'s'
param pFmtBackslash string = '${pQuote}a\\b'
param pFmtNewline string = '${pQuote}a\nb'
param pFmtDollar string = '${pQuote}\${x}'
param pBracket string = '[x'
param pBracketEscaped string = '[[x'
param pBracketPair string = '[[x]'
param pObject object = {
  a: pQuote
  'b-c': 'y'
  'true': 1
  'false': 2
  'null': 3
  if: 4
}
param pArray array = [
  pQuote
  'x'
]

output out string = '${rName}${rCount}'
