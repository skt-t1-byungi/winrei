//go:build darwin && cgo

#import <Foundation/Foundation.h>
#import <Security/Security.h>
#import <LocalAuthentication/LocalAuthentication.h>

// The ad hoc preview lacks data protection keychain entitlements. Limit
// file-based operations to the user's default keychain. LAContext alone
// does not suppress interaction for this implementation (Apple TN3137).
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
static int withCredential(const char *reference, BOOL adding, int (^run)(NSMutableDictionary *)) {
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
            } @finally {
                if (keychain) CFRelease(keychain);
                SecKeychainSetUserInteractionAllowed(previous);
            }
        }
    }
}
#pragma clang diagnostic pop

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

int winreiDeleteCredential(const char *reference) {
    return withCredential(reference, NO, ^int(NSMutableDictionary *query) {
        OSStatus status = SecItemDelete((CFDictionaryRef)query);
        return status == errSecSuccess || status == errSecItemNotFound;
    });
}
