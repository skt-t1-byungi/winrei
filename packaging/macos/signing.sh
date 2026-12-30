# shellcheck shell=bash
# Sourced from the repository root by the preview build and checks.
# Only an unset identity selects ad hoc. A failed signing request must stop.
configure_signing() {
  app_id=$1
  if [[ -z ${WINREI_SIGN_IDENTITY+x} ]]; then
    if [[ -n ${WINREI_VERSION:-} && ${WINREI_REHEARSAL:-} != 1 ]]; then
      echo 'A distribution build requires a Developer ID.' >&2
      exit 2
    fi
    signer=-
    return
  fi
  signer=$WINREI_SIGN_IDENTITY
  if [[ ! $signer =~ ^[0-9A-F]{40}$ ]]; then
    echo 'WINREI_SIGN_IDENTITY must be the uppercase Developer ID Application certificate SHA-1.' >&2
    exit 2
  fi
  local team
  team=$(security find-identity -v -p codesigning | awk -v id="$signer" '
    $2 == id && $3 == "\"Developer" && $4 == "ID" && $5 == "Application:" {print substr($NF, 2, 10)}')
  if [[ ! $team =~ ^[A-Z0-9]{10}$ ]]; then
    echo 'Expected one valid local Developer ID Application identity.' >&2
    exit 2
  fi

  # Keep the default Developer ID chain and team checks. Share the file-based
  # Keychain identity only between these two distinct code signing identifiers.
  local rule="(identifier \"$app_id\" or identifier \"$app_id.cli\") and anchor apple generic"
  rule+=" and certificate 1[field.1.2.840.113635.100.6.2.6] and certificate leaf[field.1.2.840.113635.100.6.1.13]"
  requirement=$(csreq -r="$rule and certificate leaf[subject.OU] = \"$team\"" -t)
}

verify_component() {
  local path=$1 id=$2 actual
  if [[ $signer == - ]]; then
    codesign --verify --strict --deep "$path"
    codesign -dv "$path" 2>&1 | grep -x 'Signature=adhoc'
    return
  fi
  codesign --verify --strict --deep -R="identifier \"$id\" and certificate leaf = H\"$signer\" and $requirement" "$path"
  actual=$(codesign -d -r- "$path" 2>/dev/null)
  if [[ $actual != "designated => $requirement" ]]; then
    echo "Unexpected designated requirement for $id" >&2
    exit 1
  fi
}

sign_component() {
  local path=$1 id=$2
  if [[ $signer == - ]]; then
    codesign --force --sign - "$path"
  else
    local timestamp=--timestamp=none
    if [[ -n ${WINREI_VERSION:-} ]]; then timestamp=--timestamp; fi
    codesign --force --sign "$signer" --options runtime "$timestamp" \
      --identifier "$id" -r="designated => $requirement" "$path"
  fi
  verify_component "$path" "$id"
}
