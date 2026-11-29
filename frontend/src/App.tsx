import { Link, Route, Routes } from 'react-router'
import ItemsPage from './pages/ItemsPage'
import ItemDetailPage from './pages/ItemDetailPage'
import './App.css'

function App() {
  return (
    <>
      <header className="app-header">
        <Link to="/" className="app-title">
          Merchant Dashboard
        </Link>
      </header>
      <main className="app-main">
        <Routes>
          <Route path="/" element={<ItemsPage />} />
          <Route path="/items/:id" element={<ItemDetailPage />} />
        </Routes>
      </main>
    </>
  )
}

export default App
