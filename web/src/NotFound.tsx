import { Link } from 'react-router'
import { Layout } from './Layout'
import { link, Title } from './ui'

export function NotFound() {
  return (
    <Layout title="Page not found">
      <Title>Page not found</Title>
      <Link to="/" className={link}>
        Go to the start page
      </Link>
    </Layout>
  )
}
