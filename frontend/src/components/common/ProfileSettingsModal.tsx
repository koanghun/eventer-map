import { useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { useAuth } from '../../context/AuthContext';
import {
    Dialog,
    DialogContent,
    DialogHeader,
    DialogTitle,
    DialogDescription,
} from '../ui/dialog';
import { Input } from '../ui/input';
import { Button } from '../ui/button';
import { Label } from '../ui/label';
import { toast } from '../../store/useToastStore';
import { User, Mail, Lock, CheckCircle, AlertCircle, UserX, CalendarDays, Camera } from 'lucide-react';
import UserAvatar from './UserAvatar';
import {
    usePatchUsersMe,
    usePutUsersMePassword,
    usePutUsersMeProfileImage,
    useDeleteUsersMeProfileImage,
    getListMyNotificationsQueryKey,
    usePostUsersMeLinkGoogle,
    usePostUsersMeUnlinkGoogle,
    usePostUsersMeLinkXAuthorize,
    usePostUsersMeUnlinkX,
    usePostUsersMeReauthXAuthorize,
} from '../../api/generated/user/user';
import { useGoogleLogin } from '@react-oauth/google';
import { startXOAuthRedirect } from '../../lib/xOAuth';
import { useGoogleCalendarSync } from '../../hooks/useGoogleCalendarSync';

const MAX_PROFILE_IMAGE_BYTES = 5 * 1024 * 1024;
// Thread and reply lists are keyed per event/thread, so match every cached one by path.
const AUTHORED_LIST_KEY = /^\/(events\/[^/]+\/threads|event-threads\/[^/]+\/replies)$/;
const PROFILE_IMAGE_TYPES = ['image/jpeg', 'image/png'];

interface ProfileSettingsModalProps {
    isOpen: boolean;
    onClose: () => void;
}

export default function ProfileSettingsModal({ isOpen, onClose }: ProfileSettingsModalProps) {
    const { t } = useTranslation();
    const { user, refreshUser, deleteAccount } = useAuth();
    // Let's just refresh page on profile update or leave it if AuthContext re-fetches
    const { mutateAsync: updateProfile } = usePatchUsersMe();
    const { mutateAsync: updatePassword } = usePutUsersMePassword();
    const uploadProfileImage = usePutUsersMeProfileImage();
    const removeProfileImage = useDeleteUsersMeProfileImage();
    const profileImageInputRef = useRef<HTMLInputElement>(null);
    const queryClient = useQueryClient();
    
    const [nickname, setNickname] = useState(user?.displayName || '');
    const [currentPassword, setCurrentPassword] = useState('');
    const [newPassword, setNewPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    
    const [isSubmitting, setIsSubmitting] = useState(false);

    const [isDeleteOpen, setIsDeleteOpen] = useState(false);
    const [deletePassword, setDeletePassword] = useState('');

    const linkGoogleMutation = usePostUsersMeLinkGoogle();
    const unlinkGoogleMutation = usePostUsersMeUnlinkGoogle();
    const linkXAuthorizeMutation = usePostUsersMeLinkXAuthorize();
    const unlinkXMutation = usePostUsersMeUnlinkX();
    const reauthXAuthorizeMutation = usePostUsersMeReauthXAuthorize();

    const googleCalendar = useGoogleCalendarSync();

    const googleLogin = useGoogleLogin({
        // Keep previously granted Calendar scopes out of tokens sent to our backend.
        include_granted_scopes: false,
        onSuccess: async (tokenResponse) => {
            try {
                await linkGoogleMutation.mutateAsync({
                    data: { idToken: tokenResponse.access_token }
                });
                await refreshUser();
                toast.success(t('profile.googleLinked', 'Google account linked successfully.'));
            } catch (error: any) {
                toast.apiError(error, t('profile.googleLinkFailed', 'Failed to link Google account.'));
            }
        },
        onError: () => {
            toast.error(t('profile.googleLinkFailed', 'Failed to link Google account.'));
        }
    });

    // Passwordless Google accounts re-authenticate with Google before deletion
    const googleReauth = useGoogleLogin({
        // Keep previously granted Calendar scopes out of tokens sent to our backend.
        include_granted_scopes: false,
        onSuccess: (tokenResponse) => { void finishDelete(undefined, tokenResponse.access_token); },
        onError: () => toast.error(t('profile.deleteReauthFailed', 'Google re-authentication failed.')),
    });

    if (!user) return null;

    const isGoogleLinked = user?.isGoogleLinked || false;
    const isXLinked = user?.isXLinked || false;

    const handleSaveProfile = async () => {
        setIsSubmitting(true);
        try {
            await updateProfile({ data: { displayName: nickname } });
            toast.success(t('profile.updateSuccess', 'Profile updated successfully.'));
            // Optionally reload to fetch new profile data
            window.location.reload();
        } catch (error: any) {
            toast.apiError(error, t('profile.updateFailed', 'Failed to update profile.'));
        } finally {
            setIsSubmitting(false);
        }
    };

    // The previous avatar object is deleted, so lists that embed it must refetch the new URL.
    const refreshAfterPhotoChange = async () => {
        await refreshUser();
        void queryClient.invalidateQueries({
            predicate: ({ queryKey }) => typeof queryKey[0] === 'string' && AUTHORED_LIST_KEY.test(queryKey[0]),
        });
        void queryClient.invalidateQueries({ queryKey: getListMyNotificationsQueryKey() });
    };

    const handleProfileImageSelected = async (e: React.ChangeEvent<HTMLInputElement>) => {
        const file = e.target.files?.[0];
        e.target.value = '';
        if (!file) return;
        if (!PROFILE_IMAGE_TYPES.includes(file.type)) {
            toast.error(t('profile.photoInvalidType', 'Only JPG or PNG images can be used.'));
            return;
        }
        if (file.size > MAX_PROFILE_IMAGE_BYTES) {
            toast.error(t('profile.photoTooLarge', 'The image must be 5MB or smaller.'));
            return;
        }
        try {
            await uploadProfileImage.mutateAsync({ data: { profileImage: file } });
            await refreshAfterPhotoChange();
            toast.success(t('profile.photoUpdated', 'Profile photo updated.'));
        } catch (error: any) {
            toast.apiError(error, t('profile.photoUpdateFailed', 'Failed to update your profile photo.'));
        }
    };

    const handleRemoveProfileImage = async () => {
        try {
            await removeProfileImage.mutateAsync();
            await refreshAfterPhotoChange();
            toast.success(t('profile.photoRemoved', 'Profile photo removed.'));
        } catch (error: any) {
            toast.apiError(error, t('profile.photoRemoveFailed', 'Failed to remove your profile photo.'));
        }
    };

    const isPhotoBusy = uploadProfileImage.isPending || removeProfileImage.isPending;

    const handleChangePassword = async () => {
        if (newPassword !== confirmPassword) {
            toast.error(t('profile.passwordMismatch', 'New passwords do not match.'));
            return;
        }
        setIsSubmitting(true);
        try {
            const data: any = { newPassword };
            if (currentPassword) {
                data.currentPassword = currentPassword;
            }
            await updatePassword({ data });
            await refreshUser();
            toast.success(t('profile.passwordChangeSuccess', 'Password changed successfully.'));
            setCurrentPassword('');
            setNewPassword('');
            setConfirmPassword('');
        } catch (error: any) {
            toast.apiError(error, t('profile.passwordChangeFailed', 'Failed to change password.'));
        } finally {
            setIsSubmitting(false);
        }
    };

    const finishDelete = async (password?: string, googleAccessToken?: string, xReauthToken?: string) => {
        setIsSubmitting(true);
        try {
            await deleteAccount(password, googleAccessToken, xReauthToken);
            setIsDeleteOpen(false);
            setDeletePassword('');
            onClose();
        } catch (error: any) {
            toast.apiError(error, t('profile.deleteAccountFailed', 'Failed to delete your account.'));
        } finally {
            setIsSubmitting(false);
        }
    };

    const handleDeleteAccount = () => finishDelete(user.hasPassword ? deletePassword : undefined);

    const handleXReauthDelete = async () => {
        setIsSubmitting(true);
        try {
            await startXOAuthRedirect('reauth', async () => {
                const res = await reauthXAuthorizeMutation.mutateAsync();
                return res.authorizeUrl;
            });
        } catch (error: any) {
            toast.apiError(error, t('profile.deleteXReauthFailed', 'X re-authentication failed.'));
            setIsSubmitting(false);
        }
    };

    const handleGoogleLink = async () => {
        if (isGoogleLinked) {
            // Unlink logic
            try {
                await unlinkGoogleMutation.mutateAsync();
                await refreshUser();
                toast.success(t('profile.googleUnlinked', 'Google account unlinked successfully.'));
            } catch (error: any) {
                toast.apiError(error, t('profile.googleUnlinkFailed', 'Failed to unlink Google account.'));
            }
        } else {
            googleLogin();
        }
    };

    const handleXLink = async () => {
        setIsSubmitting(true);
        try {
            if (isXLinked) {
                await unlinkXMutation.mutateAsync();
                await refreshUser();
                toast.success(t('profile.xUnlinked', 'X account unlinked successfully.'));
            } else {
                await startXOAuthRedirect('link', async () => {
                    const res = await linkXAuthorizeMutation.mutateAsync();
                    return res.authorizeUrl;
                });
                return;
            }
        } catch (error: any) {
            toast.apiError(
                error,
                isXLinked
                    ? t('profile.xUnlinkFailed', 'Failed to unlink X account.')
                    : t('profile.xLinkFailed', 'Failed to link X account.')
            );
        } finally {
            setIsSubmitting(false);
        }
    };

    return (
        <Dialog open={isOpen} onOpenChange={(open) => !open && onClose()}>
            <DialogContent className="sm:max-w-[425px] bg-background text-foreground max-h-[90vh] overflow-y-auto">
                <DialogHeader>
                    <DialogTitle className="text-xl font-bold flex items-center gap-2">
                        <User className="w-5 h-5 shrink-0" />
                        {t('profile.editTitle', 'Edit Profile')}
                    </DialogTitle>
                    <DialogDescription>
                        {t('profile.editDescription', 'You can change your profile and account settings.')}
                    </DialogDescription>
                </DialogHeader>

                <div className="grid grid-cols-1 gap-6 py-4">
                    {/* Basic Info Section */}
                    <div className="space-y-4">
                        <h4 className="text-sm font-semibold border-b pb-2">{t('profile.basicInfo', 'Basic Info')}</h4>

                        <div className="flex items-center gap-4 min-w-0">
                            <UserAvatar
                                name={user.displayName || user.email || user.xUsername}
                                imageUrl={user.profileImageUrl}
                                className="w-16 h-16 text-2xl border"
                            />
                            <div className="flex flex-col gap-2 min-w-0">
                                <div className="flex flex-wrap gap-2">
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        disabled={isPhotoBusy}
                                        onClick={() => profileImageInputRef.current?.click()}
                                    >
                                        <Camera className="w-4 h-4 mr-1.5" />
                                        {user.profileImageUrl
                                            ? t('profile.changePhoto', 'Change photo')
                                            : t('profile.uploadPhoto', 'Upload photo')}
                                    </Button>
                                    {user.profileImageUrl && (
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="sm"
                                            disabled={isPhotoBusy}
                                            onClick={handleRemoveProfileImage}
                                        >
                                            {t('profile.removePhoto', 'Remove')}
                                        </Button>
                                    )}
                                </div>
                                <p className="text-xs text-muted-foreground">
                                    {t('profile.photoHint', 'JPG or PNG, up to 5MB. Cropped to a square.')}
                                </p>
                                <input
                                    ref={profileImageInputRef}
                                    type="file"
                                    accept="image/jpeg,image/png"
                                    className="hidden"
                                    data-testid="profile-image-input"
                                    onChange={handleProfileImageSelected}
                                />
                            </div>
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="email" className="flex items-center gap-2">
                                <Mail className="w-4 h-4" />
                                {t('auth.email', 'Email')}
                            </Label>
                            <Input
                                id="email"
                                value={user.email || ''}
                                placeholder={t('profile.noEmailPlaceholder', 'No email address (signed up with X)')}
                                disabled
                                className="bg-muted/50"
                            />
                        </div>

                        <div className="space-y-2">
                            <Label htmlFor="nickname" className="flex items-center gap-2">
                                <User className="w-4 h-4" />
                                {t('auth.nickname', 'Nickname')}
                            </Label>
                            <div className="flex gap-2 min-w-0">
                                <Input
                                    id="nickname"
                                    value={nickname}
                                    onChange={(e) => setNickname(e.target.value)}
                                    className="flex-1"
                                />
                                <Button 
                                    onClick={handleSaveProfile} 
                                    disabled={isSubmitting || nickname === user.displayName}
                                    className="shrink-0"
                                >
                                    {t('common.save', 'Save')}
                                </Button>
                            </div>
                        </div>
                    </div>

                    {/* Password Section */}
                    <div className="space-y-4">
                        <h4 className="text-sm font-semibold border-b pb-2 flex items-center gap-2">
                            <Lock className="w-4 h-4" />
                            {t('profile.changePassword', 'Change Password')}
                        </h4>
                        
                        {!user.email ? (
                            <p className="text-xs text-muted-foreground bg-muted/40 border rounded-md p-3">
                                {t('profile.passwordUnavailableNoEmail', 'Accounts without an email address cannot set a password.')}
                            </p>
                        ) : (
                        <div className="space-y-3">
                            {user.hasPassword && (
                                <div className="space-y-2">
                                    <Label htmlFor="current-password">{t('profile.currentPassword', 'Current Password')}</Label>
                                    <Input
                                        id="current-password"
                                        type="password"
                                        value={currentPassword}
                                        onChange={(e) => setCurrentPassword(e.target.value)}
                                    />
                                </div>
                            )}
                            <div className="space-y-2">
                                <Label htmlFor="new-password">{t('profile.newPassword', 'New Password')}</Label>
                                <Input
                                    id="new-password"
                                    type="password"
                                    value={newPassword}
                                    onChange={(e) => setNewPassword(e.target.value)}
                                />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="confirm-password">{t('profile.confirmPassword', 'Confirm New Password')}</Label>
                                <Input
                                    id="confirm-password"
                                    type="password"
                                    value={confirmPassword}
                                    onChange={(e) => setConfirmPassword(e.target.value)}
                                />
                            </div>
                            <Button 
                                className="w-full"
                                variant="outline"
                                onClick={handleChangePassword}
                                disabled={isSubmitting || !newPassword || !confirmPassword || (user.hasPassword && !currentPassword)}
                            >
                                {user.hasPassword ? t('profile.updatePassword', 'Update Password') : t('profile.setPassword', 'Set Password')}
                            </Button>
                        </div>
                        )}
                    </div>

                    {/* Linked Accounts Section */}
                    <div className="space-y-4">
                        <h4 className="text-sm font-semibold border-b pb-2">{t('profile.linkedAccounts', 'Linked Accounts')}</h4>
                        
                        <div className="flex items-center justify-between gap-2 p-3 border rounded-lg bg-card min-w-0">
                            <div className="flex items-center gap-3 min-w-0 flex-1">
                                <div className="w-8 h-8 bg-white rounded-full flex items-center justify-center p-1 border shrink-0">
                                    <svg viewBox="0 0 24 24" className="w-full h-full">
                                        <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92c-.26 1.37-1.04 2.53-2.21 3.31v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.09z" fill="#4285F4"/>
                                        <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/>
                                        <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/>
                                        <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/>
                                    </svg>
                                </div>
                                <div className="flex flex-col min-w-0 flex-1">
                                    <span className="font-medium text-sm truncate">Google</span>
                                    <span className="text-xs text-muted-foreground flex items-center gap-1 min-w-0">
                                        {isGoogleLinked ? (
                                            <><CheckCircle className="w-3 h-3 text-green-500 shrink-0" /> <span className="truncate">{t('profile.connected', 'Connected')}</span></>
                                        ) : (
                                            <><AlertCircle className="w-3 h-3 text-yellow-500 shrink-0" /> <span className="truncate">{t('profile.notConnected', 'Not Connected')}</span></>
                                        )}
                                    </span>
                                </div>
                            </div>
                            <Button
                                variant={isGoogleLinked ? "outline" : "default"}
                                size="sm"
                                onClick={handleGoogleLink}
                                disabled={isSubmitting}
                                className="shrink-0"
                            >
                                {isGoogleLinked ? t('profile.disconnect', 'Disconnect') : t('profile.connect', 'Connect')}
                            </Button>
                        </div>

                        {googleCalendar.isAvailable && (
                            <div className="flex items-center justify-between gap-2 p-3 border rounded-lg bg-card min-w-0">
                                <div className="flex items-center gap-3 min-w-0 flex-1">
                                    <div className="w-8 h-8 bg-muted rounded-full flex items-center justify-center border shrink-0">
                                        <CalendarDays className="w-4 h-4 text-muted-foreground" />
                                    </div>
                                    <div className="flex flex-col min-w-0 flex-1">
                                        <span className="font-medium text-sm truncate">
                                            {t('googleCalendar.autoSyncTitle', 'Google Calendar')}
                                        </span>
                                        <span className="text-xs text-muted-foreground">
                                            {t('googleCalendar.autoSyncDescription', 'On this device, events you attend are added to an "Eventer Map" calendar in Google Calendar automatically and removed when you leave them.')}
                                        </span>
                                    </div>
                                </div>
                                <Button
                                    variant={googleCalendar.isAutoSyncEnabled ? 'outline' : 'default'}
                                    size="sm"
                                    onClick={
                                        googleCalendar.isAutoSyncEnabled
                                            ? googleCalendar.disableAutoSync
                                            : googleCalendar.enableAutoSync
                                    }
                                    className="shrink-0"
                                >
                                    {googleCalendar.isAutoSyncEnabled
                                        ? t('googleCalendar.autoSyncOff', 'Turn off')
                                        : t('googleCalendar.autoSyncOn', 'Turn on')}
                                </Button>
                            </div>
                        )}

                        <div className="flex items-center justify-between gap-2 p-3 border rounded-lg bg-card min-w-0">
                            <div className="flex items-center gap-3 min-w-0 flex-1">
                                <div className="w-8 h-8 bg-black text-white rounded-full flex items-center justify-center p-1.5 border border-border shrink-0">
                                    <svg viewBox="0 0 24 24" className="w-full h-full fill-current" aria-hidden="true">
                                        <path d="M18.244 2.25h3.308l-7.227 8.26 8.502 11.24H16.17l-5.214-6.817L4.99 21.75H1.68l7.73-8.835L1.254 2.25H8.08l4.713 6.231zm-1.161 17.52h1.833L7.084 4.126H5.117z" />
                                    </svg>
                                </div>
                                <div className="flex flex-col min-w-0 flex-1">
                                    <span className="font-medium text-sm truncate">X (Twitter)</span>
                                    <span className="text-xs text-muted-foreground flex items-center gap-1 min-w-0">
                                        {isXLinked ? (
                                            <>
                                                <CheckCircle className="w-3 h-3 text-green-500 shrink-0" />
                                                <span
                                                    className="truncate"
                                                    title={user.xUsername ? `@${user.xUsername}` : undefined}
                                                >
                                                    {t('profile.connected', 'Connected')}
                                                    {user.xUsername ? ` (@${user.xUsername})` : ''}
                                                </span>
                                            </>
                                        ) : (
                                            <><AlertCircle className="w-3 h-3 text-yellow-500 shrink-0" /> <span className="truncate">{t('profile.notConnected', 'Not Connected')}</span></>
                                        )}
                                    </span>
                                </div>
                            </div>
                            <Button
                                variant={isXLinked ? "outline" : "default"}
                                size="sm"
                                onClick={handleXLink}
                                disabled={isSubmitting}
                                className="shrink-0"
                            >
                                {isXLinked ? t('profile.disconnect', 'Disconnect') : t('profile.connect', 'Connect')}
                            </Button>
                        </div>
                    </div>

                    {/* Delete Account Section */}
                    <div className="pt-2 border-t">
                        <Button
                            variant="ghost"
                            className="w-full text-destructive hover:text-destructive hover:bg-destructive/10"
                            onClick={() => setIsDeleteOpen(true)}
                        >
                            <UserX className="w-4 h-4 mr-2" />
                            {t('profile.deleteAccount', 'Delete account')}
                        </Button>
                    </div>
                </div>
            </DialogContent>

            <Dialog
                open={isDeleteOpen}
                onOpenChange={(open) => {
                    if (isSubmitting) return;
                    setIsDeleteOpen(open);
                    if (!open) setDeletePassword('');
                }}
            >
                <DialogContent className="sm:max-w-[400px] bg-background text-foreground">
                    <DialogHeader>
                        <DialogTitle className="text-lg font-bold text-destructive">
                            {t('profile.deleteAccountTitle', 'Are you sure you want to delete your account?')}
                        </DialogTitle>
                        <DialogDescription>
                            {t('profile.deleteAccountDesc', 'Your account and personal data (follows, participation records, etc.) will be deleted. This cannot be undone.')}
                        </DialogDescription>
                    </DialogHeader>
                    {user.hasPassword && (
                        <div className="space-y-2">
                            <Label htmlFor="delete-password">{t('profile.currentPassword', 'Current Password')}</Label>
                            <Input
                                id="delete-password"
                                type="password"
                                value={deletePassword}
                                onChange={(e) => setDeletePassword(e.target.value)}
                                disabled={isSubmitting}
                            />
                        </div>
                    )}
                    <div className="flex justify-end flex-wrap gap-2 pt-2">
                        <Button variant="outline" onClick={() => setIsDeleteOpen(false)} disabled={isSubmitting}>
                            {t('profile.deleteAccountCancel', 'Cancel')}
                        </Button>
                        {user.hasPassword ? (
                            <Button
                                variant="destructive"
                                onClick={handleDeleteAccount}
                                disabled={isSubmitting || !deletePassword}
                            >
                                {t('profile.deleteAccountConfirm', 'Delete')}
                            </Button>
                        ) : (
                            <>
                                {isGoogleLinked && (
                                    <Button variant="destructive" onClick={() => googleReauth()} disabled={isSubmitting}>
                                        {t('profile.deleteWithGoogle', 'Re-authenticate with Google and delete')}
                                    </Button>
                                )}
                                {isXLinked && (
                                    <Button variant="destructive" onClick={handleXReauthDelete} disabled={isSubmitting}>
                                        {t('profile.deleteWithX', 'Re-authenticate with X and delete')}
                                    </Button>
                                )}
                            </>
                        )}
                    </div>
                </DialogContent>
            </Dialog>
        </Dialog>
    );
}
