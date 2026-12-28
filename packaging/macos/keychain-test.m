// Disposable client. Only this test binary can redirect Keychain operations.
#import <Security/Security.h>
static SecKeychainRef fixture;
static OSStatus testKeychain(SecPreferencesDomain domain, SecKeychainRef *out) {
    *out = (SecKeychainRef)CFRetain(fixture);
    return errSecSuccess;
}
#define SecKeychainCopyDomainDefault testKeychain
#include "../../internal/devices/keychain_darwin.m"

int main(int argc, char **argv) {
    if (argc != 5 || strcmp(argv[1], BUILD)) return 1;
    if (SecKeychainSetUserInteractionAllowed(false) != errSecSuccess ||
        SecKeychainOpen(argv[2], &fixture) != errSecSuccess ||
        SecKeychainUnlock(fixture, 4, "test", true) != errSecSuccess) return 1;

    const char *action = argv[3], *account = argv[4];
    unsigned char data[] = {0, 1, 255}, out[sizeof data];
    if (!strcmp(action, "add")) return !winreiAddCredential(account, data, sizeof data);
    if (!strcmp(action, "delete")) return !winreiDeleteCredential(account, data, sizeof data);
    if (!strcmp(action, "denied")) return winreiReadCredential(account, out, sizeof out) != 0;
    return strcmp(action, "read") || winreiReadCredential(account, out, sizeof out) != sizeof data ||
           memcmp(data, out, sizeof data);
}
