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

// Bases that the defaults below refer to (the consumer of the module declares the same symbols).
param pNum int = 2
param pFlag bool = true
param pOpt string?
param pSrcObj object = {}
param pSrcArr array = []

// Conditions and logic.
param pTernaryNum int = pFlag ? 3 : 1
param pTernaryNested int = pFlag ? (pNum > 1 ? 1 : 2) : 3
param pTernaryCond string = (pFlag ? true : false) ? 'x' : 'y'
param pEq bool = pQuote == 'x'
param pNeq bool = pQuote != 'x'
param pCaseEq bool = pQuote =~ 'x'
param pCaseNeq bool = pQuote !~ 'x'
param pNotAnd bool = !(pFlag && pFlag)
param pOrAnd bool = pFlag || pNum > 1 && pFlag
param pGrouped bool = (pFlag || pFlag) && pFlag
param pCompare bool = pNum <= 1 || pNum >= 5 || pNum < 0 || pNum > 9

// Arithmetic.
param pGroupedMath int = (pNum + 1) * 3
param pMixedMath int = pNum + 1 * 3 - pNum / 2 % 2
param pSubSub int = pNum - (pNum - 1)
param pBig int = 5000000000
param pNegative int = -5000000000
param pNegOperand int = pNum - -1
param pNegated int = -pNum

// Coalesce and safe access.
param pCoalesceChain string = pOpt ?? pQuote ?? 'x'
param pCoalesceTernary string = (pOpt ?? pQuote) == 'x' ? 'a' : 'b'
param pSafe string = pSrcObj.?a ?? 'd'
param pSafeDash string = pSrcObj[?'a-b'] ?? 'd'
param pSafeChain string = pSrcObj.?a.b ?? 'd'
param pSafeIndex string = pSrcArr[?0] ?? 'd'
param pNonNull string = pOpt!

// Interpolation.
param pInterpBraces string = '{${pQuote}}'
param pInterpMixed string = 'a${pQuote}b${pNum + 1}c${pFlag ? 'y' : 'n'}'
param pInterpEscapes string = 'it\'s ${pQuote} a\\b\n{x}'
param pInterpDollar string = '$${pQuote}'
param pInterpDollarBrace string = '\${${pQuote}}'

// Objects and arrays holding expressions.
param pNestedObject object = {
  a: pQuote
  'b-c': pNum + 1
  nested: {
    items: [
      pQuote
      pNum * 2
    ]
  }
  tern: pFlag ? 1 : 2
}
param pNestedArray array = [
  pQuote
  pNum + 1
  [
    pQuote
  ]
  {
    k: pQuote
  }
]
param pSpreadObject object = {
  ...pSrcObj
  a: 1
}
param pSpreadArray array = [
  ...pSrcArr
  1
]

// Lambdas (Bicep only allows them in a parameter default when they do not use their own variables).
param pLambdaMap array = map(pSrcArr, x => 'c')
param pLambdaMap2 array = map(pSrcArr, (x, i) => pQuote)
param pLambdaFilter array = filter(pSrcArr, x => true)
param pLambdaReduce int = reduce(pSrcArr, 0, (cur, next) => 1)
param pLambdaSort array = sort(pSrcArr, (a, b) => true)

// Function calls.
param pToLower string = toLower(pQuote)
param pSubstring string = substring(pQuote, 0, pNum - 1)
param pJson object = json('{"a":1}')
param pString string = string(pNum)
param pInt int = int('5')
param pDeployment string = deployment().name
param pItems array = items(pSrcObj)
param pFromEnd string = pSrcArr[^1]

output out string = '${rName}${rCount}'

@description('Default only valid in a parameter default; commented out in Usage.')
param pStamp string = utcNow('u')
