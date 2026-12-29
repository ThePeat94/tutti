import { useNotice } from '../ui/notice.tsx';

/** Shares the link to the room, or copies it where nothing can be shared. */
export function useInvite(code: string) {
  const notify = useNotice();
  return async () => {
    const url = `${location.origin}/r/${code}`;
    if (navigator.share && matchMedia('(pointer: coarse)').matches) {
      await navigator.share({ title: 'Listen with me on Tutti', url }).catch(() => {});
      return;
    }
    // Without https there is no clipboard, then the link has to be copied by hand.
    await (navigator.clipboard?.writeText(url) ?? Promise.reject()).then(
      () => notify('Link copied. Send it to your friends.'),
      () => notify(url),
    );
  };
}
