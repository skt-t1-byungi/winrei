//go:build darwin && cgo

#import <Foundation/Foundation.h>
#import <Security/Security.h>
#import <LocalAuthentication/LocalAuthentication.h>

int winreiReadCredential(const char *reference, void *target, int capacity) {
    @autoreleasepool {
        LAContext *context = [[LAContext alloc] init];
        context.interactionNotAllowed = YES;
        NSDictionary *query = @{
            (id)kSecClass: (id)kSecClassGenericPassword,
            (id)kSecAttrService: @"run.winrei.approved-ssh.v1",
            (id)kSecAttrAccount: [NSString stringWithUTF8String:reference],
            (id)kSecAttrSynchronizable: @NO,
            (id)kSecMatchLimit: (id)kSecMatchLimitOne,
            (id)kSecReturnData: @YES,
            (id)kSecUseAuthenticationContext: context,
        };
        CFTypeRef result = NULL;
        OSStatus status = SecItemCopyMatching((CFDictionaryRef)query, &result);
        [context release];
        int count = 0;
        if (status == errSecSuccess && result && CFGetTypeID(result) == CFDataGetTypeID()) {
            CFIndex size = CFDataGetLength((CFDataRef)result);
            if (size > 0 && size <= capacity) {
                CFDataGetBytes((CFDataRef)result, CFRangeMake(0, size), target);
                count = (int)size;
            }
        }
        if (result) CFRelease(result);
        return count;
    }
}
