import { IconDisc, IconPlaylist, IconSearch, IconVinyl } from '@tabler/icons-react';
import { NavLink } from 'react-router';
import { useCurrentRoom } from './RoomContext.ts';
import styles from './Tabs.module.css';

/** The room itself is only a tab where it does not fit next to the others. */
export function Tabs({ withRoom }: { withRoom: boolean }) {
  const { upcoming, linkTo } = useCurrentRoom();
  const tabs = [
    { page: '', label: 'Room', icon: IconDisc },
    { page: 'queue', label: 'Queue', icon: IconPlaylist, count: upcoming.length },
    { page: 'search', label: 'Search', icon: IconSearch },
    { page: 'library', label: 'Library', icon: IconVinyl },
  ].slice(withRoom ? 0 : 1);
  return (
    <nav className={styles.tabs} aria-label="Room">
      {tabs.map(({ page, label, icon: Icon, count }) => (
        <NavLink key={page} to={linkTo(page)} end={!page}>
          <Icon size={24} aria-hidden="true" />
          <span>
            {label}
            {count ? <small> {count}</small> : null}
          </span>
        </NavLink>
      ))}
    </nav>
  );
}
