import { useRef, useState, type FormEvent, type ReactNode } from 'react';
import {
    ChevronDown,
    ChevronUp,
    Edit2,
    ExternalLink,
    Heart,
    ImagePlus,
    Loader2,
    LocateFixed,
    MapPin,
    Mic2,
    RotateCcw,
    Save,
    Star,
    Trash2,
    Users,
    X,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useQueryClient, type QueryClient } from '@tanstack/react-query';
import { useAuth } from '../../context/AuthContext';
import { toast } from '../../store/useToastStore';
import { cn, getSafeExternalUrl, getSafeImageUrl } from '../../lib/utils';
import { useObjectUrl } from '../../hooks/useObjectUrl';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { CreditVoteSection } from '../common/CreditVoteSection';
import { ModificationRequestsSection } from '../common/ModificationRequestsSection';
import { RelatedLinkBadge } from '../common/RelatedLinkBadge';
import {
    getGetArtistsArtistIdFollowersQueryKey,
    getGetArtistsArtistIdQueryKey,
    getGetArtistsQueryKey,
    useDeleteArtistProfileImage,
    useDeleteArtistsArtistIdFollow,
    useGetArtistsArtistIdFollowers,
    usePostArtistsArtistIdFollow,
    usePutArtistsArtistId,
} from '../../api/generated/artists/artists';
import { getGetEventsQueryKey } from '../../api/generated/events/events';
import {
    getGetUsersMeFollowingArtistsEventsQueryKey,
    getGetUsersMeFollowingArtistsQueryKey,
    useGetUsersMeFollowingArtists,
} from '../../api/generated/user/user';
import {
    ArtistInputGender,
    type Artist,
    type ArtistInput,
    type Venue,
} from '../../api/generated/model';
import ProfileImageRightsNotice from '../common/ProfileImageRightsNotice';

const FOLLOWERS_FETCH_LIMIT = 50;
const MAX_PROFILE_IMAGE_SIZE = 5 * 1024 * 1024; // 5MB
const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png'];
const ARTIST_GENDER_OPTIONS: ArtistInputGender[] = [
    ArtistInputGender.FEMALE,
    ArtistInputGender.MALE,
    ArtistInputGender.MIXED,
    ArtistInputGender.UNKNOWN,
];

function invalidateFollowCaches(queryClient: QueryClient, artistId?: string) {
    queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsQueryKey() });
    queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() });
    if (artistId) {
        queryClient.invalidateQueries({ queryKey: getGetArtistsArtistIdFollowersQueryKey(artistId) });
    }
    queryClient.invalidateQueries({
        queryKey: getGetEventsQueryKey(),
        predicate: (q) => Boolean((q.queryKey[1] as { followingArtists?: boolean } | undefined)?.followingArtists),
    });
}

interface EntityInfoShellProps {
    icon: ReactNode;
    title: string;
    headerBadge?: ReactNode;
    status?: string;
    isLoading: boolean;
    isError: boolean;
    errorMessage: string;
    initialName?: string;
    collapsible?: boolean;
    isCollapsed?: boolean;
    onToggleCollapse?: () => void;
    panelId?: string;
    onRetry?: () => void;
    onClear?: () => void;
    children: ReactNode;
}

function EntityStatusBadge({ status }: { status?: string }) {
    const { t } = useTranslation();
    if (!status || status === 'APPROVED') return null;

    const isPending = status === 'PENDING';
    return (
        <span
            className={cn(
                'inline-flex items-center px-1.5 py-0.5 rounded-full text-[10px] font-semibold shrink-0',
                isPending
                    ? 'bg-amber-500/15 text-amber-700 dark:text-amber-300 border border-amber-500/30'
                    : 'bg-destructive/15 text-destructive border border-destructive/30'
            )}
        >
            {t(`entityInfo.status.${status}`, status)}
        </span>
    );
}

function EntityRating({ rating, ratingCount }: { rating?: number; ratingCount?: number }) {
    const { t } = useTranslation();
    if (typeof rating === 'number' && rating > 0) {
        return (
            <span className="inline-flex items-center gap-1 text-xs font-semibold text-foreground">
                <Star className="w-3.5 h-3.5 fill-amber-400 text-amber-400 shrink-0" />
                <span>{rating.toFixed(1)}</span>
                {typeof ratingCount === 'number' && ratingCount > 0 && (
                    <span className="font-normal text-muted-foreground">({ratingCount})</span>
                )}
            </span>
        );
    }

    return (
        <span className="inline-flex items-center gap-1 text-[11px] text-muted-foreground">
            <Star className="w-3.5 h-3.5 text-muted-foreground/40 shrink-0" />
            <span>{t('entityInfo.noRatings', 'No ratings')}</span>
        </span>
    );
}

function EntityInfoShell({
    icon,
    title,
    headerBadge,
    status,
    isLoading,
    isError,
    errorMessage,
    initialName,
    collapsible = false,
    isCollapsed = false,
    onToggleCollapse,
    panelId,
    onRetry,
    onClear,
    children,
}: EntityInfoShellProps) {
    const { t } = useTranslation();

    const headerTitleContent = (
        <div className="flex items-center gap-1.5 min-w-0">
            <span className="text-primary shrink-0">{icon}</span>
            <h3 className="text-xs font-bold uppercase tracking-wider text-primary truncate">
                {title}
            </h3>
            {headerBadge}
            <EntityStatusBadge status={status} />
        </div>
    );

    const showBody = !collapsible || !isCollapsed;

    return (
        <section
            className={cn(
                'border-b border-border bg-card/80 animate-in fade-in duration-200',
                showBody ? 'p-3.5 space-y-2.5' : 'px-3.5 py-2.5'
            )}
        >
            <div className="flex items-center justify-between gap-2">
                {collapsible ? (
                    <button
                        type="button"
                        onClick={onToggleCollapse}
                        aria-expanded={!isCollapsed}
                        aria-controls={panelId}
                        title={
                            isCollapsed
                                ? t('entityInfo.expand', 'Expand')
                                : t('entityInfo.collapse', 'Collapse')
                        }
                        className="flex items-center justify-between gap-2 flex-1 min-w-0 text-left group hover:opacity-85 transition-opacity"
                    >
                        {headerTitleContent}
                        <span className="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground group-hover:text-foreground shrink-0">
                            <span>
                                {isCollapsed
                                    ? t('entityInfo.collapsedHint', 'Collapsed')
                                    : t('entityInfo.collapse', 'Collapse')}
                            </span>
                            {isCollapsed ? (
                                <ChevronDown className="w-3.5 h-3.5" />
                            ) : (
                                <ChevronUp className="w-3.5 h-3.5" />
                            )}
                        </span>
                    </button>
                ) : (
                    headerTitleContent
                )}
                {onClear && (
                    <button
                        type="button"
                        onClick={onClear}
                        className="p-1 rounded-full text-muted-foreground hover:bg-muted hover:text-foreground transition-colors shrink-0"
                        title={t('performerFilter.clearFilter', 'Clear filter')}
                        aria-label={t('performerFilter.clearFilter', 'Clear filter')}
                    >
                        <X className="w-3.5 h-3.5" />
                    </button>
                )}
            </div>

            {showBody && (
                <div id={panelId}>
                    {isLoading ? (
                        <div className="space-y-2 py-1">
                            {initialName && (
                                <div className="text-sm font-bold text-foreground break-words">
                                    {initialName}
                                </div>
                            )}
                            <div className="flex items-center gap-2 text-xs text-muted-foreground">
                                <Loader2 className="w-3.5 h-3.5 animate-spin text-primary shrink-0" />
                                <span>{t('eventDetail.loading', 'Loading...')}</span>
                            </div>
                        </div>
                    ) : isError ? (
                        <div className="space-y-2 py-1">
                            {initialName && (
                                <div className="text-sm font-bold text-foreground break-words">
                                    {initialName}
                                </div>
                            )}
                            <div className="flex items-center justify-between gap-2 text-xs text-destructive bg-destructive/5 border border-destructive/20 rounded-lg px-2.5 py-2">
                                <span className="min-w-0 break-words">{errorMessage}</span>
                                {onRetry && (
                                    <button
                                        type="button"
                                        onClick={onRetry}
                                        className="inline-flex items-center gap-1 font-semibold underline shrink-0 hover:opacity-80"
                                    >
                                        <RotateCcw className="w-3 h-3" />
                                        {t('buttons.retry', 'Retry')}
                                    </button>
                                )}
                            </div>
                        </div>
                    ) : (
                        children
                    )}
                </div>
            )}
        </section>
    );
}

interface ArtistInfoCardProps {
    artistId: string;
    artist?: Artist;
    initialName?: string;
    isLoading: boolean;
    isError: boolean;
    defaultCollapsed?: boolean;
    onRetry?: () => void;
    onClear?: () => void;
}

function ArtistProfileAvatar({ src, alt }: { src: string | null; alt: string }) {
    const [imgError, setImgError] = useState(false);

    return (
        <div className="w-12 h-12 rounded-full overflow-hidden shrink-0 border border-border bg-primary/10 flex items-center justify-center">
            {src && !imgError ? (
                <img
                    src={src}
                    alt={alt}
                    className="w-full h-full object-cover"
                    onError={() => setImgError(true)}
                />
            ) : (
                <Mic2 className="w-5 h-5 text-primary" />
            )}
        </div>
    );
}

interface ArtistDirectEditFormProps {
    artist: Artist;
    onCancel: () => void;
    onUpdated: () => void;
}

    function ArtistDirectEditForm({ artist, onCancel, onUpdated }: ArtistDirectEditFormProps) {
        const { t } = useTranslation();
        const queryClient = useQueryClient();
        const fileInputRef = useRef<HTMLInputElement>(null);

        const [officialName, setOfficialName] = useState(artist.officialName ?? '');
        const [hiragana, setHiragana] = useState(artist.hiragana ?? '');
        const [disambiguation, setDisambiguation] = useState(artist.disambiguation ?? '');
        const [gender, setGender] = useState<ArtistInputGender>(
            artist.gender ?? ArtistInputGender.FEMALE
        );
        const [profileImage, setProfileImage] = useState<File | undefined>(undefined);
        const previewUrl = useObjectUrl(profileImage);
        const safeCurrentImageUrl = getSafeImageUrl(artist.profileImageUrl);

        const { user } = useAuth();
        const isAdmin = user?.role === 'ADMIN';
        const [confirmingImageDelete, setConfirmingImageDelete] = useState(false);
        const { mutateAsync: updateArtist, isPending: isUpdating } = usePutArtistsArtistId();
        const { mutateAsync: deleteProfileImage, isPending: isDeletingImage } = useDeleteArtistProfileImage();
        const isPending = isUpdating || isDeletingImage;

        const invalidateArtistQueries = (artistId: string) => {
            queryClient.invalidateQueries({ queryKey: getGetArtistsArtistIdQueryKey(artistId) });
            queryClient.invalidateQueries({ queryKey: getGetArtistsQueryKey() });
            queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsQueryKey() });
            queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() });
            queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
        };

        const handleDeleteCurrentImage = async () => {
            if (!artist.id) return;
            if (!confirmingImageDelete) {
                setConfirmingImageDelete(true);
                return;
            }
            try {
                await deleteProfileImage({ artistId: artist.id });
                invalidateArtistQueries(artist.id);
                toast.success(t('artistForm.imageDeleteSuccess', 'Profile image deleted.'));
            } catch (error) {
                toast.apiError(error, t('artistForm.imageDeleteFail', 'Failed to delete profile image.'));
            } finally {
                setConfirmingImageDelete(false);
            }
        };

        const handleImageChange = (e: React.ChangeEvent<HTMLInputElement>) => {
            const file = e.target.files?.[0];
            if (!file) return;

            if (!ALLOWED_IMAGE_TYPES.includes(file.type)) {
                toast.error(t('artistForm.invalidImageType', 'Only JPG or PNG images are allowed.'));
                e.target.value = '';
                return;
            }

            if (file.size > MAX_PROFILE_IMAGE_SIZE) {
                toast.error(t('artistForm.imageTooLarge', 'Profile image must be 5MB or smaller.'));
                e.target.value = '';
                return;
            }

            setProfileImage(file);
        };

        const handleClearSelectedImage = () => {
            setProfileImage(undefined);
            if (fileInputRef.current) {
                fileInputRef.current.value = '';
            }
        };

        const handleSubmit = async (e: FormEvent) => {
            e.preventDefault();
            if (!artist.id) return;

            const trimmedName = officialName.trim();
            if (!trimmedName || !gender) {
                toast.error(t('artistForm.missingFields', 'Official name and gender are required.'));
                return;
            }

            const payload: ArtistInput = {
                officialName: trimmedName,
                gender,
                hiragana: hiragana.trim(),
                disambiguation: disambiguation.trim(),
                ...(profileImage ? { profileImage } : {}),
            };

            try {
                await updateArtist({ artistId: artist.id, data: payload });
                invalidateArtistQueries(artist.id);
                toast.success(t('artistForm.updateSuccess', 'Performer information updated.'));
                onUpdated();
            } catch (error) {
                toast.apiError(error, t('artistForm.updateFail', 'Failed to update performer information.'));
            }
        };

        return (
            <form onSubmit={handleSubmit} className="space-y-2.5 rounded-lg border border-border bg-background/80 p-2.5 min-w-0">
                <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-bold text-primary truncate">
                        {t('artistForm.editTitle', 'Edit Performer Info')}
                    </span>
                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        onClick={onCancel}
                        disabled={isPending}
                        className="h-6 w-6 shrink-0 text-muted-foreground hover:text-foreground"
                        title={t('common.cancel', 'Cancel')}
                        aria-label={t('common.cancel', 'Cancel')}
                    >
                        <X className="w-3.5 h-3.5" />
                    </Button>
                </div>

                <div className="space-y-1 min-w-0">
                    <Label htmlFor="artist-edit-official-name" className="text-[11px] font-semibold text-muted-foreground">
                        {t('artistForm.fields.officialName', 'Official Name')} <span className="text-destructive">*</span>
                    </Label>
                    <Input
                        id="artist-edit-official-name"
                        value={officialName}
                        onChange={(e) => setOfficialName(e.target.value)}
                        placeholder={t('artistForm.fields.officialNamePlaceholder', 'Official performer name')}
                        className="h-8 text-xs bg-background min-w-0"
                        disabled={isPending}
                    />
                </div>

                <div className="grid grid-cols-2 gap-2">
                    <div className="space-y-1 min-w-0">
                        <Label htmlFor="artist-edit-hiragana" className="block truncate text-[11px] font-semibold text-muted-foreground">
                            {t('artistForm.fields.hiragana', 'Hiragana (Reading)')}
                        </Label>
                        <Input
                            id="artist-edit-hiragana"
                            value={hiragana}
                            onChange={(e) => setHiragana(e.target.value)}
                            placeholder={t('artistForm.fields.hiraganaPlaceholder', 'e.g., ぱふゅーむ (optional)')}
                            className="h-8 text-xs bg-background min-w-0"
                            disabled={isPending}
                        />
                    </div>
                    <div className="space-y-1 min-w-0">
                        <Label htmlFor="artist-edit-disambiguation" className="block truncate text-[11px] font-semibold text-muted-foreground">
                            {t('artistForm.fields.disambiguation', 'Affiliation / Disambiguation (Optional)')}
                        </Label>
                        <Input
                            id="artist-edit-disambiguation"
                            value={disambiguation}
                            maxLength={100}
                            onChange={(e) => setDisambiguation(e.target.value)}
                            placeholder={t('artistForm.fields.disambiguationPlaceholder', 'e.g., Solo singer, LE SSERAFIM, Voice actor')}
                            className="h-8 text-xs bg-background min-w-0"
                            disabled={isPending}
                        />
                    </div>
                </div>

                <div className="space-y-1">
                    <Label className="text-[11px] font-semibold text-muted-foreground">
                        {t('artistForm.fields.gender', 'Gender')} <span className="text-destructive">*</span>
                    </Label>
                    <div className="grid grid-cols-4 gap-1.5">
                        {ARTIST_GENDER_OPTIONS.map((option) => (
                            <Button
                                key={option}
                                type="button"
                                variant={gender === option ? 'default' : 'outline'}
                                size="sm"
                                onClick={() => setGender(option)}
                                disabled={isPending}
                                className={cn(
                                    'h-7 text-xs px-2 font-medium min-w-0',
                                    gender === option
                                        ? 'bg-primary text-primary-foreground'
                                        : 'bg-background text-muted-foreground hover:text-foreground'
                                )}
                            >
                                {t(`artistForm.fields.genderOptions.${option}`, option)}
                            </Button>
                        ))}
                    </div>
                </div>

            <div className="space-y-1.5 min-w-0">
                <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5">
                    <Label htmlFor="artist-edit-profile-image" className="text-[11px] font-semibold text-muted-foreground">
                        {t('artistForm.fields.profileImage', 'Profile Image (Optional)')}
                    </Label>
                    <span className="text-[10px] text-muted-foreground">
                        {t('artistForm.fields.profileImageHint', 'JPG, PNG only / Max 5MB')}
                    </span>
                </div>
                <ProfileImageRightsNotice />
                <input
                    ref={fileInputRef}
                    id="artist-edit-profile-image"
                    type="file"
                    accept="image/jpeg,image/png"
                    onChange={handleImageChange}
                    className="hidden"
                    disabled={isPending}
                />
                {profileImage && previewUrl ? (
                    <div className="flex items-center justify-between gap-2 p-2 rounded-md border border-border bg-muted/30 min-w-0">
                        <div className="flex items-center gap-2 min-w-0 flex-1">
                            <img
                                src={previewUrl}
                                alt={officialName || 'Preview'}
                                className="w-8 h-8 rounded-full object-cover border border-border shrink-0"
                            />
                            <span className="text-xs truncate text-foreground" title={profileImage.name}>
                                {profileImage.name}
                            </span>
                        </div>
                        <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            onClick={handleClearSelectedImage}
                            disabled={isPending}
                            className="h-7 w-7 shrink-0 text-muted-foreground hover:text-destructive"
                            title={t('common.cancel', 'Cancel')}
                            aria-label={t('common.cancel', 'Cancel')}
                        >
                            <X className="w-3.5 h-3.5" />
                        </Button>
                    </div>
                ) : safeCurrentImageUrl ? (
                    <div className="flex items-center justify-between gap-2 p-2 rounded-md border border-border bg-muted/20 min-w-0">
                        <ArtistProfileAvatar src={safeCurrentImageUrl} alt={officialName || artist.officialName || ''} />
                        <div className="flex flex-wrap items-center justify-end gap-1.5 min-w-0">
                            {isAdmin && (
                                <Button
                                    type="button"
                                    variant={confirmingImageDelete ? 'destructive' : 'outline'}
                                    size="sm"
                                    onClick={handleDeleteCurrentImage}
                                    disabled={isPending}
                                    className="h-7 px-2.5 text-xs shrink-0"
                                >
                                    <Trash2 className="w-3.5 h-3.5 mr-1" />
                                    {confirmingImageDelete
                                        ? t('artistForm.fields.confirmDeleteImage', 'Click again to delete')
                                        : t('artistForm.fields.deleteImage', 'Delete Image')}
                                </Button>
                            )}
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => fileInputRef.current?.click()}
                                disabled={isPending}
                                className="h-7 px-2.5 text-xs text-muted-foreground hover:text-primary shrink-0"
                            >
                                <ImagePlus className="w-3.5 h-3.5 mr-1" />
                                {t('artistForm.fields.changeImage', 'Change Image')}
                            </Button>
                        </div>
                    </div>
                ) : (
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => fileInputRef.current?.click()}
                        disabled={isPending}
                        className="h-8 w-full border-dashed text-xs text-muted-foreground hover:text-primary"
                    >
                        <ImagePlus className="w-3.5 h-3.5 mr-1.5" />
                        {t('artistForm.fields.selectImage', 'Select Image')}
                    </Button>
                )}
            </div>

            <div className="flex items-center justify-end gap-1.5 pt-1">
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={onCancel}
                    disabled={isPending}
                    className="h-7 px-2.5 text-xs"
                >
                    {t('common.cancel', 'Cancel')}
                </Button>
                <Button
                    type="submit"
                    size="sm"
                    disabled={isPending}
                    className="h-7 px-3 text-xs font-semibold"
                >
                    {isPending ? <Loader2 className="w-3.5 h-3.5 mr-1 animate-spin" /> : <Save className="w-3.5 h-3.5 mr-1" />}
                    {t('common.save', 'Save')}
                </Button>
            </div>
        </form>
                );
}

                /**
                 * 좌측 사이드바에 선택된 출연자(아티스트)의 상세 정보를 표시하는 카드 컴포넌트
                 */
                export function ArtistInfoCard(props: ArtistInfoCardProps) {
    return (
                <ArtistInfoCardContent
                    key={`${props.artistId}:${props.defaultCollapsed ?? false}`}
                    {...props}
                />
                );
}

                function ArtistInfoCardContent({
                    artistId,
                    artist,
                    initialName,
                    isLoading,
                    isError,
                    defaultCollapsed = false,
                    onRetry,
                    onClear,
}: ArtistInfoCardProps) {
    const {t} = useTranslation();
                const {isAuthenticated, user} = useAuth();
                const queryClient = useQueryClient();
                const safeProfileImageUrl = getSafeImageUrl(artist?.profileImageUrl);
                const [isCollapsed, setIsCollapsed] = useState(defaultCollapsed);
                const [isEditing, setIsEditing] = useState(false);

                const isAdmin = user?.role === 'ADMIN';
                const canDirectEdit = Boolean(
                isAuthenticated &&
                artist?.id &&
                (isAdmin || (artist.status === 'PENDING' && user?.id && artist.authorId === user.id))
                );

                const {data: followersData } = useGetArtistsArtistIdFollowers(
                artistId,
                {limit: FOLLOWERS_FETCH_LIMIT, offset: 0 },
                {
                    query: {
                    enabled: Boolean(artistId),
                staleTime: 60 * 1000,
            },
        }
                );

                const {data: followingArtists } = useGetUsersMeFollowingArtists(
                {limit: 100, offset: 0 },
                {
                    query: {
                    enabled: isAuthenticated && Boolean(artistId),
                staleTime: 60 * 1000,
            },
        }
                );

                const isFollowing = Boolean(
                isAuthenticated &&
                Array.isArray(followingArtists) &&
        followingArtists.some((item) => item.id === artistId)
                );

    const invalidateFollowQueries = () => {
                    invalidateFollowCaches(queryClient, artistId);
    };

                const followMutation = usePostArtistsArtistIdFollow({
                    mutation: {
                    onSuccess: () => {
                    invalidateFollowQueries();
                toast.success(t('entityInfo.followSuccess', 'Followed performer.'));
            },
            onError: (err) => {
                    toast.apiError(err, t('entityInfo.followFailed', 'Failed to update follow status.'));
            },
        },
    });

                const unfollowMutation = useDeleteArtistsArtistIdFollow({
                    mutation: {
                    onSuccess: () => {
                    invalidateFollowQueries();
                toast.success(t('entityInfo.unfollowSuccess', 'Unfollowed performer.'));
            },
            onError: (err) => {
                    toast.apiError(err, t('entityInfo.followFailed', 'Failed to update follow status.'));
            },
        },
    });

                const isFollowPending = followMutation.isPending || unfollowMutation.isPending;

    const handleToggleFollow = () => {
        if (!isAuthenticated) {
                    toast.info(t('auth.loginRequired', 'Login is required'));
                return;
        }
                if (!artistId || isFollowPending) return;

                if (isFollowing) {
                    unfollowMutation.mutate({ artistId });
        } else {
                    followMutation.mutate({ artistId });
        }
    };

                const displayName = artist?.officialName || initialName || '';
                const followerCount = Array.isArray(followersData) ? followersData.length : null;
                const followerLabel =
                followerCount === null
                ? null
            : followerCount >= FOLLOWERS_FETCH_LIMIT
                ? t('entityInfo.followersCountPlus', {
                    count: FOLLOWERS_FETCH_LIMIT,
                defaultValue: '{{count}}+ followers',
                })
                : t('entityInfo.followersCount', {
                    count: followerCount,
                defaultValue: '{{count}} followers',
                });

                return (
                <EntityInfoShell
                    icon={<Mic2 className="w-4 h-4" />}
                    title={t('entityInfo.artistTitle', 'Performer Info')}
                    status={artist?.status}
                    isLoading={isLoading && !artist}
                    isError={isError && !artist}
                    errorMessage={t('entityInfo.loadArtistError', 'Failed to load performer information.')}
                    initialName={initialName}
                    collapsible={true}
                    isCollapsed={isCollapsed}
                    onToggleCollapse={() => setIsCollapsed((prev) => !prev)}
                    panelId="single-artist-info-panel"
                    onRetry={onRetry}
                    onClear={onClear}
                >
                    <div className="space-y-2.5">
                        {canDirectEdit && isEditing && artist?.id ? (
                            <ArtistDirectEditForm
                                key={artist.id}
                                artist={artist}
                                onCancel={() => setIsEditing(false)}
                                onUpdated={() => setIsEditing(false)}
                            />
                        ) : (
                            <>
                                <div className="flex items-start gap-3">
                                    <ArtistProfileAvatar
                                        key={safeProfileImageUrl ?? 'empty'}
                                        src={safeProfileImageUrl}
                                        alt={displayName}
                                    />

                                    <div className="min-w-0 flex-1 space-y-0.5">
                                        <h4 className="text-sm font-bold text-foreground leading-snug break-words">
                                            {displayName}
                                        </h4>
                                        {artist?.hiragana && artist.hiragana !== displayName && (
                                            <p className="text-xs text-muted-foreground break-words">
                                                {artist.hiragana}
                                            </p>
                                        )}
                                        {artist?.disambiguation && (
                                            <span className="inline-block max-w-full mt-0.5 text-[11px] px-1.5 py-0.5 rounded bg-muted text-muted-foreground break-words">
                                                {artist.disambiguation}
                                            </span>
                                        )}
                                    </div>

                                    {canDirectEdit && (
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="icon"
                                            onClick={() => setIsEditing(true)}
                                            className="h-7 w-7 shrink-0 text-muted-foreground hover:text-foreground"
                                            title={t('buttons.edit', 'Edit')}
                                            aria-label={t('buttons.edit', 'Edit')}
                                        >
                                            <Edit2 className="w-3.5 h-3.5" />
                                        </Button>
                                    )}
                                </div>

                                <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs">
                                    {artist?.gender && (
                                        <span className="inline-flex items-center px-2 py-0.5 rounded-full bg-muted/70 text-foreground/80 text-[11px] font-medium">
                                            {t(`artistForm.fields.genderOptions.${artist.gender}`, artist.gender)}
                                        </span>
                                    )}
                                    <EntityRating rating={artist?.rating} ratingCount={artist?.ratingCount} />
                                </div>

                                < div className="flex items-center justify-between gap-2 pt-1 border-t border-border/50" >
                                    <div className="flex items-center gap-1.5 text-xs text-muted-foreground min-w-0">
                                        <Users className="w-3.5 h-3.5 text-primary/70 shrink-0" />
                                        <span className="truncate">
                                            {followerLabel ?? '-'}
                                        </span>
                                    </div>

                                    <Button
                                        type="button"
                                        size="sm"
                                        variant={isFollowing ? 'secondary' : 'outline'}
                                        disabled={isFollowPending}
                                        onClick={handleToggleFollow}
                                        className={cn(
                                            'h-7 px-2.5 text-xs font-medium shrink-0',
                                            isFollowing && 'bg-primary/15 text-primary hover:bg-primary/20 border border-primary/30'
                                        )}
                                    >
                                        {isFollowPending ? (
                                            <Loader2 className="w-3 h-3 mr-1 animate-spin" />
                                        ) : (
                                            <Heart className={cn('w-3 h-3 mr-1', isFollowing && 'fill-current')} />
                                        )}
                                        {isFollowing
                                            ? t('entityInfo.following', 'Following')
                                            : t('entityInfo.follow', 'Follow')}
                                    </Button>
                                </div>

                                {artist?.id && (
                                    <CreditVoteSection
                                        entityType="ARTIST"
                                        entityId={artist.id}
                                        status={artist.status}
                                        authorId={artist.authorId}
                                        creditScore={artist.creditScore}
                                        creditCount={artist.creditCount}
                                        myCreditScore={artist.myCreditScore}
                                        highCreditSince={artist.highCreditSince}
                                        lowCreditSince={artist.lowCreditSince}
                                    />
                                )}

                                {artist?.id && artist.status === 'APPROVED' && (
                                    <ModificationRequestsSection
                                        entityType="ARTIST"
                                        entityId={artist.id}
                                        initialValues={{
                                            officialName: artist.officialName,
                                            hiragana: artist.hiragana,
                                            disambiguation: artist.disambiguation,
                                            gender: artist.gender,
                                        }}
                                        onProposeEdit={isAdmin ? () => setIsEditing(true) : undefined}
                                    />
                                )}
                            </>
                        )}
                    </div>
                </EntityInfoShell >
                );
}

                interface VenueInfoCardProps {
                    venue ?: Venue;
                initialName?: string;
                isLoading: boolean;
                isError: boolean;
    onRetry?: () => void;
                onCenterMap?: (coords: {lat: number; lng: number }) => void;
    onClear?: () => void;
}

                /**
                 * 좌측 사이드바에 선택된 공연장(회장)의 상세 정보를 표시하는 카드 컴포넌트
                 */
                export function VenueInfoCard({
                    venue,
                    initialName,
                    isLoading,
                    isError,
                    onRetry,
                    onCenterMap,
                    onClear,
}: VenueInfoCardProps) {
    const {t} = useTranslation();

                const displayName = venue?.officialName || initialName || '';
                const hasCoordinates =
                typeof venue?.latitude === 'number' &&
                typeof venue?.longitude === 'number' &&
                !(venue.latitude === 0 && venue.longitude === 0);

                const safeLinks = Array.isArray(venue?.relatedLinks)
                ? venue.relatedLinks
            .map((raw) => getSafeExternalUrl(raw))
            .filter((safe): safe is string => safe !== null)
                : [];

                const googleMapsQuery = encodeURIComponent(venue?.address ? `${displayName} ${venue.address}` : displayName);
                const googleMapsUrl = displayName
                ? `https://www.google.com/maps/search/?api=1&query=${googleMapsQuery}`
                : null;

                return (
                <EntityInfoShell
                    icon={<MapPin className="w-4 h-4" />}
                    title={t('entityInfo.venueTitle', 'Venue Info')}
                    status={venue?.status}
                    isLoading={isLoading && !venue}
                    isError={isError && !venue}
                    errorMessage={t('entityInfo.loadVenueError', 'Failed to load venue information.')}
                    initialName={initialName}
                    onRetry={onRetry}
                    onClear={onClear}
                >
                    <div className="space-y-2">
                        <div>
                            <h4 className="text-sm font-bold text-foreground leading-snug break-words">
                                {displayName}
                            </h4>
                            {venue?.englishName && venue.englishName !== displayName && (
                                <p className="text-xs text-muted-foreground break-words">{venue.englishName}</p>
                            )}
                        </div>

                        <div className="space-y-1.5 text-xs text-muted-foreground">
                            <div className="flex items-start gap-2 min-w-0">
                                <MapPin className="w-3.5 h-3.5 text-primary/70 shrink-0 mt-0.5" />
                                <span className="min-w-0 break-words text-foreground/90">
                                    {venue?.address || t('entityInfo.addressUnknown', 'No address available')}
                                </span>
                            </div>

                            <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                                {typeof venue?.capacity === 'number' && venue.capacity > 0 && (
                                    <span className="inline-flex items-center gap-1 text-foreground/90">
                                        <Users className="w-3.5 h-3.5 text-primary/70 shrink-0" />
                                        {t('entityInfo.capacity', {
                                            capacity: venue.capacity.toLocaleString(),
                                            defaultValue: 'Capacity: {{capacity}}',
                                        })}
                                    </span>
                                )}
                                <EntityRating rating={venue?.rating} ratingCount={venue?.ratingCount} />
                            </div>

                            {safeLinks.length > 0 && (
                                <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                                    {safeLinks.map((safeUrl, idx) => (
                                        <RelatedLinkBadge
                                            key={`${safeUrl}-${idx}`}
                                            url={safeUrl}
                                        />
                                    ))}
                                </div>
                            )}
                        </div>

                        {(hasCoordinates || googleMapsUrl) && (
                            <div className="flex flex-wrap items-center gap-1.5 pt-1 border-t border-border/50">
                                {hasCoordinates && onCenterMap && (
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="outline"
                                        onClick={() =>
                                            onCenterMap({
                                                lat: venue!.latitude!,
                                                lng: venue!.longitude!,
                                            })
                                        }
                                        className="h-7 px-2.5 text-xs font-medium"
                                    >
                                        <LocateFixed className="w-3 h-3 mr-1" />
                                        {t('entityInfo.centerOnMap', 'Center on map')}
                                    </Button>
                                )}
                                {googleMapsUrl && (
                                    <a
                                        href={googleMapsUrl}
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-input bg-background hover:bg-accent hover:text-accent-foreground text-xs font-medium transition-colors"
                                    >
                                        <ExternalLink className="w-3 h-3" />
                                        Google Maps
                                    </a>
                                )}
                            </div>
                        )}

                        {venue?.id && (
                            <CreditVoteSection
                                entityType="VENUE"
                                entityId={venue.id}
                                status={venue.status}
                                authorId={venue.authorId}
                                creditScore={venue.creditScore}
                                creditCount={venue.creditCount}
                                myCreditScore={venue.myCreditScore}
                                highCreditSince={venue.highCreditSince}
                                lowCreditSince={venue.lowCreditSince}
                            />
                        )}

                        {venue?.id && venue.status === 'APPROVED' && (
                            <ModificationRequestsSection
                                entityType="VENUE"
                                entityId={venue.id}
                                initialValues={{
                                    officialName: venue.officialName,
                                    englishName: venue.englishName ?? undefined,
                                    address: venue.address,
                                    capacity: venue.capacity,
                                }}
                            />
                        )}
                    </div>
                </EntityInfoShell>
                );
}

                interface FollowingArtistsInfoCardProps {
                    resetKey ?: string;
                defaultCollapsed?: boolean;
                onSelectArtist?: (artist: {id: string; name: string }) => void;
}

                /**
                 * 복수(팔로우한) 출연자 검색 시 좌측 사이드바의 '출연자 정보'를 기본적으로 접힘('접어서 숨김') 상태로 제공하는 카드 컴포넌트
                 */
                export function FollowingArtistsInfoCard(props: FollowingArtistsInfoCardProps) {
    return (
                <FollowingArtistsInfoCardContent
                    key={`${props.resetKey ?? ''}:${props.defaultCollapsed ?? true}`}
                    {...props}
                />
                );
}

                function FollowingArtistsInfoCardContent({
                    defaultCollapsed = true,
                    onSelectArtist,
}: FollowingArtistsInfoCardProps) {
    const {t} = useTranslation();
                const {isAuthenticated} = useAuth();
                const queryClient = useQueryClient();
                const [isCollapsed, setIsCollapsed] = useState(defaultCollapsed);
                const [unfollowingId, setUnfollowingId] = useState<string | null>(null);

                const {
                    data: rawFollowingArtists,
                isLoading,
                isError,
                refetch,
    } = useGetUsersMeFollowingArtists(
                {limit: 100, offset: 0 },
                {
                    query: {
                    enabled: isAuthenticated,
                staleTime: 60 * 1000,
            },
        }
                );

                const artists = Array.isArray(rawFollowingArtists) ? rawFollowingArtists : [];

                const unfollowMutation = useDeleteArtistsArtistIdFollow({
                    mutation: {
                    onSuccess: (_data, variables) => {
                    invalidateFollowCaches(queryClient, variables.artistId);
                toast.success(t('entityInfo.unfollowSuccess', 'Unfollowed performer.'));
            },
            onError: (err) => {
                    toast.apiError(err, t('entityInfo.followFailed', 'Failed to update follow status.'));
            },
            onSettled: () => {
                    setUnfollowingId(null);
            },
        },
    });

    const handleUnfollow = (artistId?: string) => {
        if (!artistId || unfollowMutation.isPending) return;
                setUnfollowingId(artistId);
                unfollowMutation.mutate({artistId});
    };

                const headerBadge = !isLoading && !isError ? (
                <span className="inline-flex items-center px-1.5 py-0.5 rounded-full bg-primary/10 text-primary text-[10px] font-semibold shrink-0">
                    {t('entityInfo.followingArtistsCountBadge', {
                        count: artists.length,
                        defaultValue: '{{count}}',
                    })}
                </span>
                ) : null;

                return (
                <EntityInfoShell
                    icon={<Mic2 className="w-4 h-4" />}
                    title={t('entityInfo.artistTitle', 'Performer Info')}
                    headerBadge={headerBadge}
                    isLoading={isLoading}
                    isError={isError}
                    errorMessage={t('entityInfo.loadArtistError', 'Failed to load performer information.')}
                    collapsible={true}
                    isCollapsed={isCollapsed}
                    onToggleCollapse={() => setIsCollapsed((prev) => !prev)}
                    panelId="following-artists-info-panel"
                    onRetry={() => {
                        void refetch();
                    }}
                >
                    {artists.length === 0 ? (
                        <p className="text-xs text-muted-foreground py-1">
                            {t('entityInfo.noFollowingArtists', 'You are not following any performers yet.')}
                        </p>
                    ) : (
                        <ul className="max-h-56 overflow-y-auto space-y-1.5 pr-0.5">
                            {artists.map((artist) => {
                                const safeProfileUrl = getSafeImageUrl(artist.profileImageUrl);
                                const isPendingThis = unfollowingId === artist.id && unfollowMutation.isPending;

                                return (
                                    <li
                                        key={artist.id}
                                        className="flex items-center justify-between gap-2 rounded-lg border border-border/60 bg-background/60 px-2.5 py-1.5"
                                    >
                                        <button
                                            type="button"
                                            disabled={!artist.id || !artist.officialName}
                                            onClick={() => {
                                                if (artist.id && artist.officialName) {
                                                    onSelectArtist?.({ id: artist.id, name: artist.officialName });
                                                }
                                            }}
                                            className="flex items-center gap-2 min-w-0 flex-1 text-left hover:text-primary transition-colors"
                                        >
                                            <div className="w-7 h-7 rounded-full overflow-hidden shrink-0 border border-border bg-primary/10 flex items-center justify-center">
                                                {safeProfileUrl ? (
                                                    <img
                                                        src={safeProfileUrl}
                                                        alt={artist.officialName || ''}
                                                        className="w-full h-full object-cover"
                                                    />
                                                ) : (
                                                    <Mic2 className="w-3.5 h-3.5 text-primary" />
                                                )}
                                            </div>
                                            <div className="min-w-0 flex-1">
                                                <p className="text-xs font-semibold text-foreground truncate">
                                                    {artist.officialName}
                                                </p>
                                                {typeof artist.rating === 'number' && artist.rating > 0 && (
                                                    <span className="inline-flex items-center gap-0.5 text-[10px] text-muted-foreground">
                                                        <Star className="w-2.5 h-2.5 fill-amber-400 text-amber-400" />
                                                        {artist.rating.toFixed(1)}
                                                    </span>
                                                )}
                                            </div>
                                        </button>
                                        <Button
                                            type="button"
                                            size="sm"
                                            variant="ghost"
                                            disabled={isPendingThis || unfollowMutation.isPending}
                                            onClick={() => handleUnfollow(artist.id)}
                                            title={t('entityInfo.unfollowButton', 'Unfollow')}
                                            aria-label={t('entityInfo.unfollowButton', 'Unfollow')}
                                            className="h-7 px-2 text-xs text-primary hover:bg-primary/10 shrink-0"
                                        >
                                            {isPendingThis ? (
                                                <Loader2 className="w-3 h-3 animate-spin" />
                                            ) : (
                                                <Heart className="w-3 h-3 fill-current" />
                                            )}
                                        </Button>
                                    </li>
                                );
                            })}
                        </ul>
                    )}
                </EntityInfoShell>
                );
}
