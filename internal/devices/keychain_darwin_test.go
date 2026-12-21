//go:build darwin && cgo

package devices

import (
	"crypto/rand"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeychainRejectsAmbiguousReferences(t *testing.T) {
	for _, ref := range []string{"", " ", "abc\x00suffix", "abc\n", "\xff", "é", strings.Repeat("x", 129)} {
		if keychainReference.MatchString(ref) {
			t.Fatal("accepted invalid reference")
		}
		if _, err := keychainCredential(ref); err != ErrDenied ||
			addKeychainCredential(ref, []byte{1}) != ErrDenied || deleteKeychainCredential(ref, []byte{1}) != ErrDenied {
			t.Fatal("invalid reference did not fail closed")
		}
	}
	ref := rand.Text()
	if !keychainReference.MatchString(ref) || addKeychainCredential(ref, nil) != ErrDenied ||
		addKeychainCredential(ref, make([]byte, maxCredentialSize+1)) != ErrDenied ||
		deleteKeychainCredential(ref, nil) != ErrDenied || deleteKeychainCredential(ref, make([]byte, maxCredentialSize+1)) != ErrDenied {
		t.Fatal("invalid size accepted or fresh reference rejected")
	}
}

// Compile a separate, disposable Keychain client so that the production
// binary cannot redirect credential operations. No default or search list
// changes. The fixture uses no real credential data.
func TestDisposableKeychain(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "check")
	build := exec.CommandContext(t.Context(), "clang", "-x", "objective-c", "-",
		"-Wno-deprecated-declarations", "-framework", "Foundation", "-framework", "Security",
		"-framework", "LocalAuthentication", "-o", bin)
	build.Stdin = strings.NewReader(`
#import <Foundation/Foundation.h>
#import <Security/Security.h>
static SecKeychainRef fixture;
static OSStatus fixtureDefault(SecPreferencesDomain domain, SecKeychainRef *out) {
    assert(domain == kSecPreferencesDomainUser);
    *out = (SecKeychainRef)CFRetain(fixture);
    return errSecSuccess;
}
static CFDictionaryRef scoped(CFDictionaryRef request, BOOL adding) {
    NSDictionary *q = (NSDictionary *)request;
    Boolean ui = true;
    assert(SecKeychainGetUserInteractionAllowed(&ui) == errSecSuccess && !ui);
    assert([q[(id)kSecAttrService] isEqual:@"run.winrei.approved-ssh.v1"]);
    assert([q[(id)kSecAttrAccount] length] > 0);
    assert([q[(id)kSecAttrSynchronizable] isEqual:@NO]);
    if (adding) assert(q[(id)kSecUseKeychain] == (id)fixture);
    else assert([q[(id)kSecMatchSearchList] isEqual:@[(id)fixture]]);
    return request;
}
static BOOL swapBeforeDelete;
static OSStatus deleteItem(SecKeychainItemRef item) {
    SecKeychainRef keychain = NULL;
    assert(SecKeychainItemCopyKeychain(item, &keychain) == errSecSuccess && CFEqual(keychain, fixture));
    CFRelease(keychain);
    if (swapBeforeDelete) {
        swapBeforeDelete = NO;
        assert(SecKeychainItemDelete(item) == errSecSuccess);
        assert(SecKeychainAddGenericPassword(fixture, strlen("run.winrei.approved-ssh.v1"),
            "run.winrei.approved-ssh.v1", 9, "fixture-b", 3, "new", NULL) == errSecSuccess);
    }
    return SecKeychainItemDelete(item);
}
#define SecKeychainCopyDomainDefault fixtureDefault
#define SecItemAdd(q, r) SecItemAdd(scoped(q, YES), r)
#define SecItemCopyMatching(q, r) SecItemCopyMatching(scoped(q, NO), r)
#define SecKeychainItemDelete(item) deleteItem(item)
#include "keychain_darwin.m"

int main(int argc, char **argv) {
    assert(argc == 2);
    Boolean before, after;
    assert(SecKeychainGetUserInteractionAllowed(&before) == errSecSuccess);
    if (SecKeychainCreate(argv[1], 4, "test", false, NULL, &fixture) != errSecSuccess) return 1;
    unsigned char in[] = {1, 0, 255}, out[3] = {};
    const char *a = "fixture-a", *b = "fixture-b";
    assert(winreiReadCredential(a, out, sizeof out) == -1);
    assert(winreiAddCredential(a, in, sizeof in));
    assert(!winreiAddCredential(a, "bad", 3));
    assert(winreiReadCredential("Fixture-a", out, sizeof out) == -1);
    assert(winreiAddCredential(b, "two", 3));
    assert(!winreiReadCredential(a, out, 2));
    assert(winreiReadCredential(a, out, sizeof out) == 3 && !memcmp(out, in, 3));
    assert(!winreiDeleteCredential(a, "bad", 3));
    assert(!winreiDeleteCredential(a, in, 2));
    assert(winreiReadCredential(a, out, sizeof out) == 3 && !memcmp(out, in, 3));
    assert(winreiDeleteCredential(a, in, 3) && winreiDeleteCredential(a, in, 3));
    assert(winreiReadCredential(a, out, sizeof out) == -1);
    assert(winreiReadCredential(b, out, sizeof out) == 3 && !memcmp(out, "two", 3));
    assert(SecKeychainLock(fixture) == errSecSuccess);
    assert(winreiReadCredential(b, out, sizeof out) == 0);
    assert(!winreiAddCredential(a, in, sizeof in));
    assert(!winreiDeleteCredential(b, "two", 3));
    assert(SecKeychainUnlock(fixture, 4, "test", true) == errSecSuccess);
    assert(winreiReadCredential(b, out, sizeof out) == 3);
    swapBeforeDelete = YES;
    assert(!winreiDeleteCredential(b, "two", 3));
    assert(!swapBeforeDelete);
    assert(!winreiDeleteCredential(b, "two", 3));
    assert(winreiReadCredential(b, out, sizeof out) == 3 && !memcmp(out, "new", 3));
    assert(winreiDeleteCredential(b, "new", 3));
    assert(SecKeychainGetUserInteractionAllowed(&after) == errSecSuccess && before == after);
    assert(SecKeychainDelete(fixture) == errSecSuccess);
    CFRelease(fixture);
}
`)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("compile disposable fixture: %v\n%s", err, out)
	}
	if out, err := exec.CommandContext(t.Context(), bin, filepath.Join(dir, "fixture.keychain")).CombinedOutput(); err != nil {
		t.Fatalf("disposable keychain: %v\n%s", err, out)
	}
}
