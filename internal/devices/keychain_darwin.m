//go:build darwin && cgo

#include <string.h>
#include <sys/stat.h>
#include <sys/syslimits.h>
#include <CommonCrypto/CommonDigest.h>
#import <Foundation/Foundation.h>
#import <Security/Security.h>
#import <LocalAuthentication/LocalAuthentication.h>

// The ad hoc preview lacks data protection keychain entitlements. Limit
// file-based operations to the user's default keychain. LAContext alone
// does not suppress interaction for this implementation (Apple TN3137).
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
static int withUserKeychain(int (^run)(SecKeychainRef)) {
    @autoreleasepool {
        @synchronized (@"run.winrei.approved-ssh.v1") {
            Boolean previous;
            if (SecKeychainGetUserInteractionAllowed(&previous) != errSecSuccess ||
                SecKeychainSetUserInteractionAllowed(false) != errSecSuccess) return 0;
            SecKeychainRef keychain = NULL;
            @try {
                SecKeychainStatus status;
                if (SecKeychainCopyDomainDefault(kSecPreferencesDomainUser, &keychain) != errSecSuccess ||
                    !keychain || SecKeychainGetStatus(keychain, &status) != errSecSuccess ||
                    !(status & kSecUnlockStateStatus)) return 0;

                return run(keychain);
            } @finally {
                if (keychain) CFRelease(keychain);
                SecKeychainSetUserInteractionAllowed(previous);
            }
        }
    }
}

int winreiKeychainIdentity(const char *reference, unsigned char *digest) {
    return withUserKeychain(^int(SecKeychainRef keychain) {
        char path[PATH_MAX], canonical[PATH_MAX];
        UInt32 length = sizeof path;
        struct stat info;
        if (SecKeychainGetPath(keychain, &length, path) != errSecSuccess ||
            !length || length >= sizeof path || path[0] != '/') return 0;
        path[length] = 0;
        if (!realpath(path, canonical) || stat(canonical, &info) || !S_ISREG(info.st_mode)) return 0;
        NSMutableData *input = [NSMutableData dataWithBytes:reference length:strlen(reference) + 1];
        [input appendBytes:canonical length:strlen(canonical)];
        return CC_SHA256(input.bytes, (CC_LONG)input.length, digest) != NULL;
    });
}
#pragma clang diagnostic pop

static int withCredential(const char *reference, BOOL adding, int (^run)(NSMutableDictionary *)) {
    return withUserKeychain(^int(SecKeychainRef keychain) {
        LAContext *context = [[[LAContext alloc] init] autorelease];
        context.interactionNotAllowed = YES;
        NSMutableDictionary *query = [NSMutableDictionary dictionaryWithDictionary:@{
            (id)kSecClass: (id)kSecClassGenericPassword,
            (id)kSecAttrService: @"run.winrei.approved-ssh.v1",
            (id)kSecAttrAccount: [NSString stringWithUTF8String:reference],
            (id)kSecAttrSynchronizable: @NO,
            (id)kSecUseAuthenticationContext: context,
        }];
        if (adding) query[(id)kSecUseKeychain] = (id)keychain;
        else query[(id)kSecMatchSearchList] = @[(id)keychain];
        return run(query);
    });
}

int winreiReadCredential(const char *reference, void *target, int capacity) {
    return withCredential(reference, NO, ^int(NSMutableDictionary *query) {
        query[(id)kSecMatchLimit] = (id)kSecMatchLimitOne;
        query[(id)kSecReturnData] = @YES;
        CFTypeRef result = NULL;
        OSStatus status = SecItemCopyMatching((CFDictionaryRef)query, &result);
        int count = status == errSecItemNotFound ? -1 : 0;
        if (status == errSecSuccess && result && CFGetTypeID(result) == CFDataGetTypeID()) {
            CFIndex size = CFDataGetLength((CFDataRef)result);
            if (size > 0 && size <= capacity) {
                CFDataGetBytes((CFDataRef)result, CFRangeMake(0, size), target);
                count = (int)size;
            }
        }
        if (result) CFRelease(result);
        return count;
    });
}

int winreiAddCredential(const char *reference, const void *data, int size) {
    return withCredential(reference, YES, ^int(NSMutableDictionary *query) {
        query[(id)kSecValueData] = [NSData dataWithBytes:data length:size];
        return SecItemAdd((CFDictionaryRef)query, NULL) == errSecSuccess;
    });
}

// Read the bytes and the transient item reference together. Deleting by
// service and account alone could remove another enrollment after a swap.
int winreiDeleteCredential(const char *reference, const void *expected, int size) {
    return withCredential(reference, NO, ^int(NSMutableDictionary *query) {
        NSMutableDictionary *lookup = [[query mutableCopy] autorelease];
        lookup[(id)kSecReturnData] = @YES;
        lookup[(id)kSecReturnRef] = @YES;
        CFTypeRef result = NULL;
        OSStatus status = SecItemCopyMatching((CFDictionaryRef)lookup, &result);
        if (result) [(id)result autorelease];
        if (status != errSecSuccess || !result || CFGetTypeID(result) != CFDictionaryGetTypeID()) return 0;
        NSDictionary *record = (NSDictionary *)result;
        NSData *data = record[(id)kSecValueData];
        id item = record[(id)kSecValueRef];
        if (!item || ![data isKindOfClass:[NSData class]] || data.length != size ||
            timingsafe_bcmp(data.bytes, expected, size) != 0) return 0;

#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
        // Use the item directly. The file-based SecItemDelete shim can
        // resolve a fresh match by account even with kSecMatchItemList.
        if (CFGetTypeID((CFTypeRef)item) != SecKeychainItemGetTypeID()) return 0;
        status = SecKeychainItemDelete((SecKeychainItemRef)item);
#pragma clang diagnostic pop
        if (status != errSecSuccess) return 0;
        return SecItemCopyMatching((CFDictionaryRef)query, NULL) == errSecItemNotFound;
    });
}
